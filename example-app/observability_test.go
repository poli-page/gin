package main

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newFlakyAPI answers 503 to the first request and 404 TEMPLATE_NOT_FOUND to
// the next ones, so one render retries once and then fails for good. The
// options point a client at it.
func newFlakyAPI(t *testing.T) []option.RequestOption {
	t.Helper()
	calls := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"SERVICE_UNAVAILABLE","detail":"try again"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"TEMPLATE_NOT_FOUND","detail":"no such template"}`))
	}))
	t.Cleanup(api.Close)
	t.Setenv("POLI_PAGE_API_KEY", demoTestKey)
	return []option.RequestOption{option.WithBaseURL(api.URL), option.WithRetryDelay(time.Millisecond)}
}

func render(t *testing.T, client *polipage.Client) {
	t.Helper()
	_, err := client.Render.PDF(t.Context(), polipage.RenderInput{Project: "billing", Template: "invoice"})
	require.Error(t, err)
}

func TestLoggingClient_LogsTheRetryAndTheFailure(t *testing.T) {
	var out bytes.Buffer
	client := newLoggingClient(slog.New(slog.NewTextHandler(&out, nil)), newFlakyAPI(t)...)

	render(t, client)

	assert.Contains(t, out.String(), "level=WARN msg=polipage.retry attempt=2")
	assert.Contains(t, out.String(), "reason_code=SERVICE_UNAVAILABLE")
	assert.Contains(t, out.String(), "level=ERROR msg=polipage.error code=TEMPLATE_NOT_FOUND status=404")
}

func TestObservedRouter_InstallsTheClientOfTheEnvironment(t *testing.T) {
	r := newObservedRouter(newFlakyAPI(t)...)
	r.GET("/preview", renderPreviewHandler)

	w := get(r, "/preview")

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestMeteredClient_CountsTheRetryAndTheFailure(t *testing.T) {
	retries := renderRetries.WithLabelValues("SERVICE_UNAVAILABLE")
	failures := renderErrors.WithLabelValues("TEMPLATE_NOT_FOUND")
	retriesBefore, failuresBefore := testutil.ToFloat64(retries), testutil.ToFloat64(failures)

	render(t, newMeteredClient(newFlakyAPI(t)...))

	assert.InDelta(t, 1, testutil.ToFloat64(retries)-retriesBefore, 0)
	assert.InDelta(t, 1, testutil.ToFloat64(failures)-failuresBefore, 0)
}

func TestLogRenderErrors_LogsTheErrorOfTheRequest(t *testing.T) {
	for name, tc := range map[string]struct {
		handler gin.HandlerFunc
		want    string // empty when nothing is logged
	}{
		"a queued SDK error": {
			func(c *gin.Context) {
				_ = c.Error(&polipage.Error{Code: "QUOTA_EXCEEDED", StatusCode: 429, RequestID: "req_1"})
			},
			"msg=polipage.request_failed route=/invoices/:id code=QUOTA_EXCEEDED status=429 request_id=req_1\n",
		},
		"another queued error": {func(c *gin.Context) { _ = c.Error(errors.New("boom")) }, ""},
		"no error":             {func(c *gin.Context) { c.Status(http.StatusNoContent) }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			r := gin.New()
			r.Use(logRenderErrors(slog.New(slog.NewTextHandler(&out, nil))))
			r.GET("/invoices/:id", tc.handler)

			get(r, "/invoices/INV-7")

			_, logged, _ := strings.Cut(out.String(), "level=ERROR ")
			assert.Equal(t, tc.want, logged)
		})
	}
}
