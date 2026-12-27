// A handler that depends on a narrow interface, so that a test can fake it.
package main

import (
	"context"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// InvoiceRenderer is what InvoiceController needs from the SDK, nothing more.
type InvoiceRenderer interface {
	PDF(ctx context.Context, in polipage.RenderInput, opts ...option.RequestOption) ([]byte, error)
}

// InvoiceController serves invoices with its Renderer.
type InvoiceController struct {
	Renderer InvoiceRenderer
}

// Show renders the invoice named in the path.
func (h *InvoiceController) Show(c *gin.Context) {
	pdf, err := h.Renderer.PDF(c.Request.Context(), polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": c.Param("id")},
	})
	if err != nil {
		polipagegin.WriteError(c, err)
		return
	}
	polipagegin.PDF(c, pdf, polipagegin.PDFOptions{Filename: "invoice.pdf"})
}

// mountInvoices wires the controller for production: client.Render is the renderer.
func mountInvoices(r gin.IRouter, client *polipage.Client) {
	h := &InvoiceController{Renderer: client.Render}
	r.GET("/invoices/:id", h.Show)
}
