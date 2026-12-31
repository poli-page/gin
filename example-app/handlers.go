package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	polipage "github.com/poli-page/sdk-go"
)

// Demo fixtures shared by all render handlers. The "getting-started"
// project + "welcome" template, provisioned into every organization's
// sandbox environment, is the canonical demo content; the API key
// selects the environment.
const (
	demoProject  = "getting-started"
	demoTemplate = "welcome"
	// missingTemplate is the template slug every Poli Page demo renders
	// to show a 404 TEMPLATE_NOT_FOUND.
	missingTemplate = "does-not-exist"
)

const demoName = "SDK Demo"

// queryOr returns the query parameter key, or fallback when it is absent
// or empty.
func queryOr(c *gin.Context, key, fallback string) string {
	if v := c.Query(key); v != "" {
		return v
	}
	return fallback
}

// demoInput builds the SDK input of the render routes from the optional
// project, template and name query parameters. With none, it is the
// canonical demo input. Demo only: a real app chooses the project and
// template on the server (or checks them against an allowlist) and takes
// only the data from the request, since the API key can render every
// template it reaches. The download filename stays welcome.pdf whatever
// template is rendered.
func demoInput(c *gin.Context) polipage.RenderInput {
	return polipage.RenderInput{
		Project:  queryOr(c, "project", demoProject),
		Template: queryOr(c, "template", demoTemplate),
		Data:     map[string]any{"name": queryOr(c, "name", demoName)},
	}
}

// thumbnailOptions reads the optional shortSide and format (png, jpeg,
// webp) query parameters. An absent one is not sent, and the API checks
// the range of any shortSide but 0, which is refused here.
func thumbnailOptions(c *gin.Context) (polipage.ThumbnailOptions, error) {
	var opts polipage.ThumbnailOptions
	invalid := func(message string) error {
		return &polipage.Error{Code: polipage.ErrCodeValidationError, StatusCode: http.StatusBadRequest, Message: message}
	}
	if raw := c.Query("shortSide"); raw != "" {
		shortSide, err := strconv.Atoi(raw)
		if err != nil {
			return opts, invalid("shortSide must be an integer")
		}
		// The SDK omits a zero shortSide, so the API would never see it.
		if shortSide == 0 {
			return opts, invalid("shortSide must not be 0")
		}
		opts.ShortSide = shortSide
	}
	switch format := polipage.ThumbnailFormat(c.Query("format")); format {
	case "":
	case polipage.ThumbnailFormatPNG, polipage.ThumbnailFormatJPEG, polipage.ThumbnailFormatWebP:
		opts.Format = format
	default:
		return opts, invalid("format must be png, jpeg or webp")
	}
	return opts, nil
}

// registerRoutes wires the demo routes of the Poli Page SDK demo
// contract (GET /render/pdf, GET /render/stream, GET /render/preview,
// POST /documents, GET|DELETE /documents/:id,
// GET /documents/:id/preview, GET /documents/:id/thumbnails,
// GET /documents/:id/proof, GET /documents/:id/verify, GET /me),
// POST /render/file, GET /errors/not-found, and the demo page
// (see static/demo-manifest.json). Handlers are paper-thin — pull the
// client off c, call one SDK method, hand the result to a polipagegin
// helper, or queue the error with c.Error for the middleware's error
// handler. Production handlers
// in real Gin apps look the same, except that they do not let the
// request choose the project or template (see demoInput).
func registerRoutes(r *gin.Engine, assets embed.FS) {
	// The shared Poli Page demo page: the kit's page at /, its files under
	// /poli-demo/ (vendored, never edited here) and the manifest it reads.
	kitFS, err := fs.Sub(assets, "static/poli-demo")
	if err != nil {
		panic(err)
	}
	// FileFromFS would answer index.html with a redirect to ./, so the
	// page and the manifest are read from the embedded files and sent whole.
	serveEmbedded := func(fsys fs.FS, name, contentType string) gin.HandlerFunc {
		return func(c *gin.Context) {
			body, err := fs.ReadFile(fsys, name)
			if err != nil {
				_ = c.Error(err)
				return
			}
			c.Header("Cache-Control", "no-store")
			c.Data(http.StatusOK, contentType, body)
		}
	}
	r.GET("/", serveEmbedded(kitFS, "index.html", "text/html; charset=utf-8"))
	r.GET("/demo-manifest.json", serveEmbedded(assets, "static/demo-manifest.json", "application/json; charset=utf-8"))
	r.StaticFS("/poli-demo", http.FS(kitFS))

	r.GET("/render/pdf", renderPDFHandler)
	r.GET("/render/stream", renderPDFStreamHandler)
	r.GET("/render/preview", renderPreviewHandler)
	r.POST("/render/file", renderFileHandler)
	r.POST("/documents", postDocumentHandler)
	r.GET("/documents/:id", getDocumentHandler)
	r.GET("/documents/:id/preview", getDocumentPreviewHandler)
	r.GET("/documents/:id/thumbnails", getDocumentThumbnailsHandler)
	r.GET("/documents/:id/proof", getDocumentProofHandler)
	r.GET("/documents/:id/verify", getDocumentVerifyHandler)
	r.DELETE("/documents/:id", deleteDocumentHandler)
	r.GET("/me", whoamiHandler)
	r.GET("/errors/not-found", notFoundErrorHandler)
}

func renderPDFHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	pdf, err := client.Render.PDF(c.Request.Context(), demoInput(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	polipagegin.PDF(c, pdf, polipagegin.PDFOptions{Filename: "welcome.pdf", Inline: true})
}

func renderPDFStreamHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	body, err := client.Render.PDFStream(c.Request.Context(), demoInput(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	defer func() { _ = body.Close() }()
	polipagegin.PDFStream(c, body, polipagegin.PDFOptions{Filename: "welcome.pdf", Inline: true})
}

func renderPreviewHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	result, err := client.Render.Preview(c.Request.Context(), demoInput(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	polipagegin.Preview(c, result.HTML)
}

// renderFileHandler streams a PDF straight to disk via polipage.RenderToFile.
// Memory-bounded regardless of PDF size — the SDK pipes the body through
// io.Copy without buffering. Parent directories are created if missing.
func renderFileHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	path := filepath.Join("output", "welcome.pdf")
	if err := polipage.RenderToFile(c.Request.Context(), client, demoInput(c), path); err != nil {
		_ = c.Error(err)
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"path":      path,
		"sizeBytes": info.Size(),
	})
}

func postDocumentHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	doc, err := client.Render.Document(c.Request.Context(), demoInput(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	// The whole descriptor, plus "id": the key the demo page reads to unlock
	// the stored-document calls ("documentId" is the SDK's own name for it).
	c.JSON(http.StatusOK, struct {
		*polipage.DocumentDescriptor
		ID string `json:"id"`
	}{doc, doc.DocumentID})
}

func getDocumentHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	doc, err := client.Documents.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	polipagegin.DocumentRedirect(c, doc)
}

func getDocumentPreviewHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	result, err := client.Documents.Preview(c.Request.Context(), c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	polipagegin.Preview(c, result.HTML)
}

func getDocumentThumbnailsHandler(c *gin.Context) {
	opts, err := thumbnailOptions(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	client := polipagegin.ClientFrom(c)
	thumbs, err := client.Documents.Thumbnails(c.Request.Context(), c.Param("id"), opts)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, thumbs)
}

func getDocumentProofHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	proof, err := client.Documents.Proof(c.Request.Context(), c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, proof)
}

// getDocumentVerifyHandler checks a stored document's integrity: it reads
// the document's SHA-256 and asks the API which documents have a PDF with
// that hash. A real app verifies the hash of a PDF it holds.
func getDocumentVerifyHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	doc, err := client.Documents.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	if doc.SHA256 == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "the document has no recorded SHA-256"})
		return
	}
	result, err := client.Documents.Verify(c.Request.Context(), *doc.SHA256)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func deleteDocumentHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	if err := client.Documents.Delete(c.Request.Context(), c.Param("id")); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

// whoamiHandler answers the identity of the API key: how it authenticates,
// the key and its organization.
func whoamiHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	identity, err := client.Auth.Whoami(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, identity)
}

// notFoundErrorHandler renders a template that does not exist so the
// caller can exercise the error handler end-to-end. The API answers
// 404 TEMPLATE_NOT_FOUND; the middleware's default error handler answers
// 404 with the error's ToPayload() body {code, message, status, requestId}.
func notFoundErrorHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	_, err := client.Render.PDF(c.Request.Context(), polipage.RenderInput{
		Project:  demoProject,
		Template: missingTemplate,
		Data:     map[string]any{},
	})
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unexpected": "no error returned for template " + missingTemplate})
}
