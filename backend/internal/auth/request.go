package auth

import (
	"context"
	"net/http"
	"strings"
)

// The strict handler interface hands operations only their parameters and
// body, so anything a handler needs from the raw request has to be lifted into
// the context by middleware. Sessions record the user agent they were created
// from, which is what this carries.

type requestInfoKey struct{}

// RequestInfo is the part of the raw request that handlers may need.
type RequestInfo struct {
	UserAgent string
}

// RequestInfoMiddleware records request metadata on the context.
func RequestInfoMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := RequestInfo{UserAgent: truncate(r.UserAgent(), 512)}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, info)))
	})
}

// UserAgentFrom returns the request's user agent, or nil when it was absent.
func UserAgentFrom(ctx context.Context) *string {
	info, ok := ctx.Value(requestInfoKey{}).(RequestInfo)
	if !ok || strings.TrimSpace(info.UserAgent) == "" {
		return nil
	}
	return &info.UserAgent
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}
