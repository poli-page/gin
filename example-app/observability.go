package main

// The SDK's lifecycle hooks and a per-request log, for the Observability page (see snippets_test.go).

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// newLoggingClient builds a client whose hooks write one log line per retry and
// per terminal failure; the extra options come last.
func newLoggingClient(logger *slog.Logger, extra ...option.RequestOption) *polipage.Client {
	opts := []option.RequestOption{
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithLogger(logger),
		option.WithOnRetry(func(e polipage.RetryEvent) {
			attrs := []slog.Attr{
				slog.Int("attempt", e.Attempt),
				slog.Float64("delay_ms", e.DelayMs),
			}
			var pe *polipage.Error
			if errors.As(e.Reason, &pe) {
				attrs = append(attrs, slog.String("reason_code", pe.Code))
			}
			logger.LogAttrs(context.Background(), slog.LevelWarn, "polipage.retry", attrs...)
		}),
		option.WithOnError(func(err error) {
			var pe *polipage.Error
			if errors.As(err, &pe) {
				logger.Error("polipage.error",
					"code", pe.Code, "status", pe.StatusCode,
					"request_id", pe.RequestID, "message", pe.Message)
				return
			}
			logger.Error("polipage.error", "err", err)
		}),
	}
	return polipage.NewClient(append(opts, extra...)...)
}

// logRenderErrors logs the SDK error a handler queued with c.Error, along with
// the route of the request that failed.
func logRenderErrors(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		var pe *polipage.Error
		if queued := c.Errors.Last(); queued != nil && errors.As(queued.Err, &pe) {
			logger.Error("polipage.request_failed",
				"route", c.FullPath(), "code", pe.Code,
				"status", pe.StatusCode, "request_id", pe.RequestID)
		}
	}
}

// newObservedRouter installs a logging client that writes JSON lines to stdout.
func newObservedRouter(extra ...option.RequestOption) *gin.Engine {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	r := gin.Default()
	r.Use(polipagegin.Middleware(newLoggingClient(logger, extra...)))
	return r
}
