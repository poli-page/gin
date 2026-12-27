package main

// Patterns the demo routes do not use. The README and the docs pages show these
// functions as their snippets (see snippets_test.go).

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// newClientFromEnv builds the client from the POLI_PAGE_* variables, with a
// programmatic option on top.
func newClientFromEnv() (*polipage.Client, error) {
	cfg, err := polipagegin.FromEnv()
	if err != nil {
		return nil, err // names the offending variable
	}
	opts := append(cfg.Options(), option.WithLogger(slog.Default()))
	return polipage.NewClient(opts...), nil
}

// newClientInCode configures the client in code; the extra options come last.
func newClientInCode(extra ...option.RequestOption) *polipage.Client {
	opts := []option.RequestOption{
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithTimeout(30 * time.Second),
		option.WithMaxRetries(2),
	}
	return polipage.NewClient(append(opts, extra...)...)
}

// newInvoiceRouter serves one invoice route behind the middleware.
func newInvoiceRouter(client *polipage.Client) *gin.Engine {
	r := gin.Default() // Default includes gin.Recovery()
	r.Use(polipagegin.Middleware(client))
	r.GET("/invoices/:number", invoiceHandler)
	return r
}

// invoiceHandler renders the invoice named in the path and writes any SDK
// error itself.
func invoiceHandler(c *gin.Context) {
	client := polipagegin.ClientFrom(c)
	number := c.Param("number")

	pdf, err := client.Render.PDF(c.Request.Context(), polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": number},
	})
	if err != nil {
		polipagegin.WriteError(c, err)
		return
	}
	polipagegin.PDF(c, pdf, polipagegin.PDFOptions{Filename: "invoice-" + number + ".pdf"})
}

// mountDevGroup installs primary on the router and secondary on /dev.
func mountDevGroup(r *gin.Engine, primary, secondary *polipage.Client) {
	r.Use(polipagegin.Middleware(primary))

	dev := r.Group("/dev")
	dev.Use(polipagegin.Middleware(secondary))
	dev.GET("/preview", renderPreviewHandler) // ClientFrom returns secondary here
}

// clientOrNil is a soft accessor: it does not panic when the middleware is
// missing.
func clientOrNil(c *gin.Context) *polipage.Client {
	v, ok := c.Get(polipagegin.ContextKey)
	if !ok {
		return nil
	}
	client, _ := v.(*polipage.Client)
	return client
}

// abortByErrorKind answers the status that fits the kind of an SDK error.
func abortByErrorKind(c *gin.Context, err error) {
	var pe *polipage.Error
	if !errors.As(err, &pe) {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	switch {
	case pe.IsAuthError():
		c.AbortWithStatus(http.StatusUnauthorized)
	case pe.IsRateLimitError():
		c.AbortWithStatus(http.StatusTooManyRequests)
	case pe.IsNetworkError():
		c.AbortWithStatus(http.StatusBadGateway)
	default:
		c.AbortWithStatus(http.StatusInternalServerError)
	}
}
