// Prometheus counters fed by the SDK's hooks, for the Observability page.
package main

import (
	"errors"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	renderRetries = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "polipage_render_retries_total",
		Help: "Total retries emitted by the Poli Page SDK.",
	}, []string{"reason"})

	renderErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "polipage_render_errors_total",
		Help: "Total terminal errors emitted by the Poli Page SDK.",
	}, []string{"code"})
)

// newMeteredClient builds a client that counts retries and terminal failures;
// the extra options come last.
func newMeteredClient(extra ...option.RequestOption) *polipage.Client {
	opts := []option.RequestOption{
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithOnRetry(func(e polipage.RetryEvent) {
			reason := "unknown"
			var pe *polipage.Error
			if errors.As(e.Reason, &pe) {
				reason = pe.Code
			}
			renderRetries.WithLabelValues(reason).Inc()
		}),
		option.WithOnError(func(err error) {
			code := "unknown"
			var pe *polipage.Error
			if errors.As(err, &pe) {
				code = pe.Code
			}
			renderErrors.WithLabelValues(code).Inc()
		}),
	}
	return polipage.NewClient(append(opts, extra...)...)
}
