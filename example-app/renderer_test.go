// A handler test with a fake renderer: no network, no API key, no middleware.
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
	"github.com/stretchr/testify/assert"
)

type fakeRenderer struct {
	gotIn polipage.RenderInput
	pdf   []byte
	err   error
}

func (f *fakeRenderer) PDF(_ context.Context, in polipage.RenderInput, _ ...option.RequestOption) ([]byte, error) { //nolint:gocritic // hugeParam: the signature is the SDK's
	f.gotIn = in
	return f.pdf, f.err
}

func TestInvoiceController_Show(t *testing.T) {
	quota := &polipage.Error{Code: "QUOTA_EXCEEDED", StatusCode: http.StatusTooManyRequests}

	for name, tc := range map[string]struct {
		renderer    fakeRenderer
		status      int
		contentType string
	}{
		"a rendered invoice": {fakeRenderer{pdf: []byte("%PDF-1.4")}, http.StatusOK, "application/pdf"},
		"an SDK error":       {fakeRenderer{err: quota}, http.StatusTooManyRequests, "application/json; charset=utf-8"},
	} {
		t.Run(name, func(t *testing.T) {
			r := gin.New() // TestMain already pinned gin.TestMode.
			h := &InvoiceController{Renderer: &tc.renderer}
			r.GET("/invoices/:id", h.Show)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/invoices/42", http.NoBody))

			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.contentType, w.Header().Get("Content-Type"))
			assert.Equal(t, "42", tc.renderer.gotIn.Data["invoiceNumber"])
		})
	}
}
