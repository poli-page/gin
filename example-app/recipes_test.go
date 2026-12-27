package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secondaryTestKey = "pp_sandbox_fedcba9876543210fedcba9876543210"

// newRecipeAPI serves templateNotFoundAPI and records the Authorization header
// of the last request.
func newRecipeAPI(t *testing.T) (url string, authorization *string, lastBody func() map[string]any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler, lastBody := templateNotFoundAPI(t)
	authorization = new(string)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*authorization = r.Header.Get("Authorization")
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(api.Close)
	return api.URL, authorization, lastBody
}

func testClient(apiURL, key string) *polipage.Client {
	return polipage.NewClient(option.WithAPIKey(key), option.WithBaseURL(apiURL))
}

func get(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, http.NoBody))
	return w
}

func TestRecipeClients_SendTheKeyOfTheEnvironment(t *testing.T) {
	for name, build := range map[string]func(t *testing.T, apiURL string) *polipage.Client{
		"newClientFromEnv": func(t *testing.T, apiURL string) *polipage.Client {
			t.Setenv("POLI_PAGE_BASE_URL", apiURL)
			client, err := newClientFromEnv()
			require.NoError(t, err)
			return client
		},
		"newClientInCode": func(_ *testing.T, apiURL string) *polipage.Client {
			return newClientInCode(option.WithBaseURL(apiURL))
		},
	} {
		t.Run(name, func(t *testing.T) {
			apiURL, authorization, _ := newRecipeAPI(t)
			t.Setenv("POLI_PAGE_API_KEY", demoTestKey)

			get(newInvoiceRouter(build(t, apiURL)), "/invoices/INV-7")

			assert.Equal(t, "Bearer "+demoTestKey, *authorization)
		})
	}
}

func TestNewClientFromEnv_ReturnsTheConfigurationError(t *testing.T) {
	t.Setenv("POLI_PAGE_API_KEY", "")

	_, err := newClientFromEnv()

	assert.ErrorIs(t, err, polipagegin.ErrInvalidConfig)
}

func TestInvoiceRouter_RendersTheNumberedInvoiceAndWritesItsError(t *testing.T) {
	apiURL, _, lastBody := newRecipeAPI(t)

	w := get(newInvoiceRouter(testClient(apiURL, demoTestKey)), "/invoices/INV-7")

	assert.Equal(t, map[string]any{
		"project": "billing", "template": "invoice",
		"data": map[string]any{"invoiceNumber": "INV-7"},
	}, lastBody())
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE_NOT_FOUND")
}

func TestInvoiceHandler_AnswersThePDFNamedAfterTheInvoice(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var origin string
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/render", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"documentId":"doc_1","presignedPdfUrl":"` + origin + `/storage/doc_1.pdf"}`))
	})
	api.HandleFunc("GET /storage/doc_1.pdf", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("%PDF-1.7"))
	})
	fake := httptest.NewServer(api)
	t.Cleanup(fake.Close)
	origin = fake.URL

	w := get(newInvoiceRouter(testClient(origin, demoTestKey)), "/invoices/INV-7")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "%PDF-1.7", w.Body.String())
	assert.Contains(t, w.Header().Get("Content-Disposition"), `filename="invoice-INV-7.pdf"`)
}

func TestMountInvoices_RendersWithTheClient(t *testing.T) {
	apiURL, _, lastBody := newRecipeAPI(t)
	r := gin.New()
	mountInvoices(r, testClient(apiURL, demoTestKey))

	w := get(r, "/invoices/INV-7")

	assert.Equal(t, map[string]any{"invoiceNumber": "INV-7"}, lastBody()["data"])
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestMountDevGroup_UsesTheSecondClientUnderDevOnly(t *testing.T) {
	apiURL, authorization, _ := newRecipeAPI(t)
	r := gin.New()
	mountDevGroup(r, testClient(apiURL, demoTestKey), testClient(apiURL, secondaryTestKey))
	r.GET("/preview", renderPreviewHandler)

	for path, key := range map[string]string{"/dev/preview": secondaryTestKey, "/preview": demoTestKey} {
		get(r, path)
		assert.Equal(t, "Bearer "+key, *authorization, path)
	}
}

func TestClientOrNil(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	assert.Nil(t, clientOrNil(c))

	client := testClient("http://127.0.0.1:0", demoTestKey)
	c.Set(polipagegin.ContextKey, client)
	assert.Same(t, client, clientOrNil(c))
}

func TestAbortByErrorKind(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		status int
	}{
		"auth":          {&polipage.Error{StatusCode: http.StatusForbidden}, http.StatusUnauthorized},
		"rate limit":    {&polipage.Error{StatusCode: http.StatusTooManyRequests}, http.StatusTooManyRequests},
		"network":       {&polipage.Error{Code: polipage.ErrCodeNetworkError}, http.StatusBadGateway},
		"other SDK":     {&polipage.Error{StatusCode: http.StatusNotFound}, http.StatusInternalServerError},
		"not SDK error": {errors.New("boom"), http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			abortByErrorKind(c, tc.err)

			assert.True(t, c.IsAborted())
			assert.Equal(t, tc.status, c.Writer.Status())
		})
	}
}
