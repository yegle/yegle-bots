package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"cloud.google.com/go/compute/metadata"
)

type ctxKey string

const traceKey ctxKey = "gcp_trace"

var (
	projectID string
	once      sync.Once
)

type ContextHandler struct {
	slog.Handler
}

func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if trace, ok := ctx.Value(traceKey).(string); ok {
		r.AddAttrs(slog.String("logging.googleapis.com/trace", trace))
	}
	return h.Handler.Handle(ctx, r)
}

func TraceMiddleware(next http.Handler) http.Handler {
	pid := getProjectID()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("X-Cloud-Trace-Context")
		if header != "" {
			// Format is usually "TRACE_ID/SPAN_ID;o=TRACE_TRUE"
			traceID := strings.Split(header, "/")[0]
			fullTrace := fmt.Sprintf("projects/%s/traces/%s", pid, traceID)

			ctx := context.WithValue(r.Context(), traceKey, fullTrace)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func getProjectID() string {
	once.Do(func() {
		// 1. Check environment variable (Standard for GAE/Cloud Run)
		projectID = os.Getenv("GOOGLE_CLOUD_PROJECT")
		if projectID != "" {
			return
		}

		// 2. Fallback to Metadata Server (works on all GCP compute)
		if metadata.OnGCE() {
			id, err := metadata.ProjectID()
			if err == nil {
				projectID = id
				return
			}
		}

		// 3. Local fallback
		projectID = "local-project"
	})
	return projectID
}
