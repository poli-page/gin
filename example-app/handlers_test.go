package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// demoTestKey is a well-formed sandbox key for the demo's SDK client.
const demoTestKey = "pp_sandbox_0123456789abcdef0123456789abcdef"

// newDemoServer builds the demo router the way main does, with the SDK
// client pointed at a fake Poli Page API.
func newDemoServer(t *testing.T, api http.Handler) *gin.Engine {
	t.Helper()
	fake := httptest.NewServer(api)
	t.Cleanup(fake.Close)

	r, err := newRouter(polipagegin.Config{APIKey: demoTestKey, BaseURL: fake.URL})
	require.NoError(t, err)
	return r
}

func TestNotFoundDemo_AnswersTemplateNotFoundThroughTheErrorHandler(t *testing.T) {
	var gotBody map[string]any
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/render", func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "req_demo_1")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"TEMPLATE_NOT_FOUND","detail":"Template does-not-exist not found"}`))
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/errors/not-found", http.NoBody))

	assert.Equal(t, map[string]any{
		"project":  "getting-started",
		"template": "does-not-exist",
		"data":     map[string]any{},
	}, gotBody)
	require.Equal(t, http.StatusNotFound, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, map[string]any{
		"code":      "TEMPLATE_NOT_FOUND",
		"status":    float64(404),
		"message":   "Template does-not-exist not found",
		"requestId": "req_demo_1",
	}, body)
}

func TestRenderDemos_SendNoVersion(t *testing.T) {
	var gotBody map[string]any
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/render", func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"documentId":"doc_1","expiresAt":"2026-10-27T00:00:00Z"}`))
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/documents", http.NoBody))

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, map[string]any{
		"project":  "getting-started",
		"template": "welcome",
		"data":     map[string]any{"name": "SDK Demo"},
	}, gotBody)
}

func TestPostDocument_AnswersTheIDTheKitReads(t *testing.T) {
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/render", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"documentId":"doc_1","expiresAt":"2026-10-27T00:00:00Z"}`))
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/documents", http.NoBody))

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	// The kit unlocks the stored-document calls from a string `id`.
	assert.Equal(t, "doc_1", body["id"])
	assert.Equal(t, "doc_1", body["documentId"])
}

// The fake API fails the test when called, so only gin's own unmatched-route
// 404 passes, never an upstream 404 relayed by the error handler.
func TestRemovedDemoRoutes_AreGone(t *testing.T) {
	removed := []string{"/render/error", "/api/render/preview", "/api/render/error"}
	r := newDemoServer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		t.Errorf("fake API called for %s %s", req.Method, req.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))

	for _, route := range r.Routes() {
		assert.NotContains(t, removed, route.Path, "%s %s is registered", route.Method, route.Path)
	}
	for _, path := range removed {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, http.NoBody))
		assert.Equal(t, http.StatusNotFound, w.Code, path)
		assert.Equal(t, "404 page not found", w.Body.String(), path)
	}
}

func TestDocumentPreviewDemo_ServesTheStoredHTML(t *testing.T) {
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/documents/doc_1/preview", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Document-Page-Count", "1")
		_, _ = w.Write([]byte("<p>welcome</p>"))
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/documents/doc_1/preview", http.NoBody))

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "<p>welcome</p>", w.Body.String())
}

func TestDocumentProofDemo_AnswersTheProofAsJSON(t *testing.T) {
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/documents/doc_1/proof", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jws":"a.b.c","proof":{"type":"poli-page.document-proof","version":1,"document":{"id":"doc_1","state":"available"}}}`))
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/documents/doc_1/proof", http.NoBody))

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		JWS   string `json:"jws"`
		Proof struct {
			Document struct {
				ID string `json:"id"`
			} `json:"document"`
		} `json:"proof"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "a.b.c", body.JWS)
	assert.Equal(t, "doc_1", body.Proof.Document.ID)
}

func TestDocumentVerifyDemo_VerifiesTheStoredDocumentsHash(t *testing.T) {
	const hash = "93e31154c364805a3ef8c904bc257f5ef77600c31b67d392704cd6e1e9cd0657"
	var gotBody map[string]any
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/documents/doc_1", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"documentId":"doc_1","sha256":"` + hash + `"}`))
	})
	api.HandleFunc("POST /v1/integrity/verify", func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"matches":[{"documentId":"doc_1","state":"available"}]}`))
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/documents/doc_1/verify", http.NoBody))

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, map[string]any{"sha256": hash}, gotBody)
	assert.Contains(t, w.Body.String(), `"documentId":"doc_1"`)
}

func TestDocumentVerifyDemo_AnswersConflictWhenTheDocumentHasNoHash(t *testing.T) {
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/documents/doc_1", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"documentId":"doc_1","sha256":null}`))
	})
	api.HandleFunc("POST /v1/integrity/verify", func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("verify must not be called without a hash")
	})
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/documents/doc_1/verify", http.NoBody))

	require.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), "no recorded SHA-256")
}

// The stream route makes the SDK call (render, then the start of the
// download) before it writes a status or a header, so an SDK error is
// answered by the error handler as JSON, never as a committed 200 PDF.
func TestRenderStreamDemo_SDKErrorsAreAnsweredAsJSON(t *testing.T) {
	notFound := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "req_stream_404")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"TEMPLATE_NOT_FOUND","detail":"Template 'welcome' not found in project 'getting-started'.","requestId":"req_stream_404"}`))
	}
	drop := func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if assert.NoError(t, err) {
			_ = conn.Close()
		}
	}
	cases := []struct {
		name       string
		render     http.HandlerFunc
		storage    http.HandlerFunc
		wantStatus int
		wantBody   string
	}{
		{
			name:       "render 404",
			render:     notFound,
			wantStatus: http.StatusNotFound,
			wantBody:   `{"code":"TEMPLATE_NOT_FOUND","message":"Template 'welcome' not found in project 'getting-started'.","status":404,"requestId":"req_stream_404"}`,
		},
		{
			name:       "render network error",
			render:     drop,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"code":"network_error","message":"Network request failed","status":503,"requestId":null}`,
		},
		{
			name: "download cut before its first byte",
			storage: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/pdf")
				w.Header().Set("Content-Length", "1000")
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				conn, _, err := w.(http.Hijacker).Hijack()
				if assert.NoError(t, err) {
					_ = conn.Close()
				}
			},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"code":"DOWNLOAD_FAILED","message":"Failed to download PDF: network error","status":null,"requestId":null}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var origin string
			api := http.NewServeMux()
			api.HandleFunc("POST /v1/render", func(w http.ResponseWriter, r *http.Request) {
				if tc.render != nil {
					tc.render(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"documentId":"doc_1","presignedPdfUrl":"` + origin + `/storage/doc_1.pdf"}`))
			})
			api.HandleFunc("GET /storage/doc_1.pdf", func(w http.ResponseWriter, r *http.Request) {
				if tc.storage == nil {
					t.Errorf("download requested after a failed render")
					return
				}
				tc.storage(w, r)
			})
			fake := httptest.NewUnstartedServer(api)
			fake.Config.SetKeepAlivesEnabled(false)
			fake.Start()
			t.Cleanup(fake.Close)
			origin = fake.URL
			r, err := newRouter(polipagegin.Config{APIKey: demoTestKey, BaseURL: fake.URL})
			require.NoError(t, err)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/render/stream", http.NoBody))

			assert.Equal(t, tc.wantStatus, w.Code)
			assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
			assert.Empty(t, w.Header().Get("Content-Disposition"))
			assert.Empty(t, w.Header().Get("X-Accel-Buffering"))
			assert.JSONEq(t, tc.wantBody, w.Body.String())
		})
	}
}

// templateNotFoundAPI answers every render with the API's 404
// TEMPLATE_NOT_FOUND after recording the request body it received, so a
// test reads the SDK input without needing a PDF to download.
// It returns the handler and a func reading the last recorded body.
func templateNotFoundAPI(t *testing.T) (handler http.Handler, lastBody func() map[string]any) {
	t.Helper()
	var gotBody map[string]any
	notFound := func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "req_demo_2")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"TEMPLATE_NOT_FOUND","detail":"Template not found"}`))
	}
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/render", notFound)
	api.HandleFunc("POST /v1/preview", notFound)
	return api, func() map[string]any { return gotBody }
}

func TestRenderDemos_TakeProjectTemplateAndNameFromTheQuery(t *testing.T) {
	routes := []struct{ method, path string }{
		{http.MethodGet, "/render/pdf"},
		{http.MethodGet, "/render/stream"},
		{http.MethodPost, "/render/file"},
		{http.MethodPost, "/documents"},
		{http.MethodGet, "/render/preview"},
	}
	cases := []struct {
		name  string
		query string
		want  map[string]any
	}{
		{
			name:  "no parameter keeps the default input",
			query: "",
			want: map[string]any{
				"project": "getting-started", "template": "welcome",
				"data": map[string]any{"name": "SDK Demo"},
			},
		},
		{
			name:  "name reaches data.name",
			query: "?name=Ada",
			want: map[string]any{
				"project": "getting-started", "template": "welcome",
				"data": map[string]any{"name": "Ada"},
			},
		},
		{
			name:  "project and template",
			query: "?project=invoices&template=receipt",
			want: map[string]any{
				"project": "invoices", "template": "receipt",
				"data": map[string]any{"name": "SDK Demo"},
			},
		},
		{
			name:  "empty parameters fall back to the defaults",
			query: "?project=&template=&name=",
			want: map[string]any{
				"project": "getting-started", "template": "welcome",
				"data": map[string]any{"name": "SDK Demo"},
			},
		},
	}
	for _, route := range routes {
		for _, tc := range cases {
			t.Run(route.method+" "+route.path+" "+tc.name, func(t *testing.T) {
				api, gotBody := templateNotFoundAPI(t)
				r := newDemoServer(t, api)

				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(route.method, route.path+tc.query, http.NoBody))

				assert.Equal(t, tc.want, gotBody())
			})
		}
	}
}

func TestRenderPDFDemo_UnknownTemplateAnswersTemplateNotFound(t *testing.T) {
	api, gotBody := templateNotFoundAPI(t)
	r := newDemoServer(t, api)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/render/pdf?template=does-not-exist", http.NoBody))

	assert.Equal(t, "does-not-exist", gotBody()["template"])
	require.Equal(t, http.StatusNotFound, w.Code)
	assert.JSONEq(t,
		`{"code":"TEMPLATE_NOT_FOUND","message":"Template not found","status":404,"requestId":"req_demo_2"}`,
		w.Body.String())
}

func TestThumbnailsDemo_PassesShortSideAndFormatToTheSDK(t *testing.T) {
	cases := []struct {
		name  string
		query string
		want  map[string]any
	}{
		{"no parameter sends no option", "", map[string]any{}},
		{"empty parameters send no option", "?shortSide=&format=", map[string]any{}},
		{"short side alone", "?shortSide=300", map[string]any{"thumbnails": map[string]any{"shortSide": float64(300)}}},
		{"format alone", "?format=png", map[string]any{"thumbnails": map[string]any{"format": "png"}}},
		{"short side and format", "?shortSide=300&format=webp", map[string]any{"thumbnails": map[string]any{"shortSide": float64(300), "format": "webp"}}},
		{"jpeg format", "?format=jpeg", map[string]any{"thumbnails": map[string]any{"format": "jpeg"}}},
		{"short side the API judges", "?shortSide=1500", map[string]any{"thumbnails": map[string]any{"shortSide": float64(1500)}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody map[string]any
			api := http.NewServeMux()
			api.HandleFunc("POST /v1/documents/doc_1/thumbnails", func(w http.ResponseWriter, r *http.Request) {
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"thumbnails":[]}`))
			})
			r := newDemoServer(t, api)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/documents/doc_1/thumbnails"+tc.query, http.NoBody))

			require.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, tc.want, gotBody)
		})
	}
}

func TestThumbnailsDemo_RejectsUnreadableParametersWithTheErrorPayload(t *testing.T) {
	cases := []struct {
		name    string
		query   string
		message string
	}{
		{"short side not a number", "?shortSide=abc", "shortSide must be an integer"},
		{"short side not a whole number", "?shortSide=1.5", "shortSide must be an integer"},
		{"zero short side", "?shortSide=0", "shortSide must not be 0"},
		{"unknown format", "?format=gif", "format must be png, jpeg or webp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newDemoServer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				t.Errorf("fake API called for %s %s", req.Method, req.URL.Path)
				w.WriteHeader(http.StatusOK)
			}))

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/documents/doc_1/thumbnails"+tc.query, http.NoBody))

			require.Equal(t, http.StatusBadRequest, w.Code)
			assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
			assert.JSONEq(t,
				`{"code":"VALIDATION_ERROR","message":"`+tc.message+`","status":400,"requestId":null}`,
				w.Body.String())
		})
	}
}

// demoManifest is the shape of static/demo-manifest.json that the tests read.
type demoManifest struct {
	Framework string `json:"framework"`
	Package   string `json:"package"`
	Version   string `json:"version"`
	Docs      string `json:"docs"`
	Setup     string `json:"setup"`
	Calls     []struct {
		ID     string `json:"id"`
		Group  string `json:"group"`
		Method string `json:"method"`
		Route  string `json:"route"`
		Code   string `json:"code"`
	} `json:"calls"`
}

func readManifest(t *testing.T) demoManifest {
	t.Helper()
	raw, err := os.ReadFile("static/demo-manifest.json")
	require.NoError(t, err)
	var m demoManifest
	require.NoError(t, json.Unmarshal(raw, &m))
	return m
}

func TestDemoPage_ServesTheKitPageManifestAndKitFiles(t *testing.T) {
	r := newDemoServer(t, http.NewServeMux())

	for _, tc := range []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/", "text/html", `<base href="/poli-demo/"`},
		{"/demo-manifest.json", "application/json", `"framework": "Gin"`},
		{"/poli-demo/demo.js", "text/javascript", "/demo-manifest.json"},
		{"/poli-demo/demo.css", "text/css", "midnight"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, http.NoBody))

			assert.Equal(t, http.StatusOK, w.Code)
			assert.Contains(t, w.Header().Get("Content-Type"), tc.contentType)
			assert.Contains(t, w.Body.String(), tc.contains)
		})
	}
}

func TestDemoPage_DropsTheOldPage(t *testing.T) {
	r := newDemoServer(t, http.NewServeMux())

	for _, path := range []string{"/static/demo.js", "/static/demo.css"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, http.NoBody))
		assert.Equal(t, http.StatusNotFound, w.Code, path)
	}
}

func TestDemoManifest_EveryCodeIsTheHandlersOwnSource(t *testing.T) {
	m := readManifest(t)
	source, err := os.ReadFile("handlers.go")
	require.NoError(t, err)

	require.Len(t, m.Calls, 13)
	for _, call := range m.Calls {
		t.Run(call.ID, func(t *testing.T) {
			require.NotEmpty(t, strings.TrimSpace(call.Code))
			// The snippet is the handler's body less its one tab of indentation.
			assert.Contains(t, string(source), "\t"+strings.ReplaceAll(call.Code, "\n", "\n\t"))
		})
	}
}

func TestDemoManifest_SetupIsTheRoutersOwnSource(t *testing.T) {
	m := readManifest(t)
	source, err := os.ReadFile("main.go")
	require.NoError(t, err)

	require.NotEmpty(t, strings.TrimSpace(m.Setup))
	// The snippet is newRouter's body less its one tab of indentation
	// (blank lines carry none).
	indented := strings.ReplaceAll("\t"+strings.ReplaceAll(m.Setup, "\n", "\n\t"), "\t\n", "\n")
	assert.Contains(t, string(source), indented)
}

func TestDemoManifest_VersionIsThePinnedPackageVersion(t *testing.T) {
	m := readManifest(t)
	gomod, err := os.ReadFile("go.mod")
	require.NoError(t, err)

	pin := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(m.Package) + ` v(\S+)\s*$`).FindSubmatch(gomod)
	require.NotNil(t, pin, "go.mod does not require %s", m.Package)
	assert.Equal(t, string(pin[1]), m.Version)
	assert.Equal(t, "Gin", m.Framework)
	assert.Equal(t, "https://poli-page.github.io/gin/", m.Docs)
}

func TestDemoManifest_EveryRouteIsRegistered(t *testing.T) {
	m := readManifest(t)
	registered := map[string]bool{}
	for _, route := range newDemoServer(t, http.NewServeMux()).Routes() {
		registered[route.Method+" "+route.Path] = true
	}

	for _, call := range m.Calls {
		route := strings.ReplaceAll(call.Route, "{id}", ":id")
		assert.True(t, registered[call.Method+" "+route], "%s %s", call.Method, route)
	}
}

func TestDemoManifest_EveryDemoRouteHasACall(t *testing.T) {
	m := readManifest(t)
	called := map[string]bool{}
	for _, call := range m.Calls {
		called[call.Method+" "+strings.ReplaceAll(call.Route, "{id}", ":id")] = true
	}

	for _, route := range newDemoServer(t, http.NewServeMux()).Routes() {
		switch route.Path {
		case "/", "/demo-manifest.json", "/poli-demo":
			continue
		}
		if strings.HasPrefix(route.Path, "/poli-demo/") || strings.HasPrefix(route.Path, "/static/") {
			continue
		}
		if route.Method == http.MethodGet || route.Method == http.MethodPost || route.Method == http.MethodDelete {
			assert.True(t, called[route.Method+" "+route.Path], "%s %s has no manifest call", route.Method, route.Path)
		}
	}
}

// sdk.pin names the sdk-go commit go.mod requires, and api-contract.pin is
// that commit's own, read from the SDK's module directory.
func TestSDKPin_AgreesWithGoModAndTheContractPin(t *testing.T) {
	gomod, err := os.ReadFile("go.mod")
	require.NoError(t, err)
	match := regexp.MustCompile(`(?m)^\s*github\.com/poli-page/sdk-go v\S+-([0-9a-f]{12})\s*$`).FindSubmatch(gomod)
	if match == nil {
		t.Skip("go.mod requires a tagged sdk-go version, not a pseudo-version")
	}

	pin, err := os.ReadFile("../sdk.pin")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(strings.TrimSpace(string(pin))), 12)
	assert.Equal(t, string(match[1]), strings.TrimSpace(string(pin))[:12])

	sdkDir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/poli-page/sdk-go").Output()
	require.NoError(t, err)
	sdkContract, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(sdkDir)), "api-contract.pin"))
	require.NoError(t, err)
	contract, err := os.ReadFile("../api-contract.pin")
	require.NoError(t, err)
	assert.Equal(t, string(sdkContract), string(contract))
}

// The kit lists only the groups it knows: a call of another group would not be on the page.
func TestDemoManifest_EveryGroupIsOneTheKitShows(t *testing.T) {
	script, err := os.ReadFile("static/poli-demo/demo.js")
	require.NoError(t, err)
	groups := regexp.MustCompile(`(?m)^const GROUPS = \[(.*)\];$`).FindSubmatch(script)
	require.NotNil(t, groups, "demo.js has no GROUPS list")

	for _, call := range readManifest(t).Calls {
		assert.Contains(t, string(groups[1]), "'"+call.Group+"'", "call %s", call.ID)
	}
}

func TestPoliDemoKit_EveryFileMatchesItsStamp(t *testing.T) {
	raw, err := os.ReadFile("static/poli-demo/STAMP.json")
	require.NoError(t, err)
	var stamp struct {
		Files map[string]string `json:"files"`
	}
	require.NoError(t, json.Unmarshal(raw, &stamp))
	require.NotEmpty(t, stamp.Files)

	for name, want := range stamp.Files {
		content, err := os.ReadFile(filepath.Join("static", "poli-demo", name))
		require.NoError(t, err, name)
		sum := sha256.Sum256(content)
		assert.Equal(t, want, hex.EncodeToString(sum[:]), name)
	}
}
