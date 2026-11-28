package middleware

import (
	"context"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return len(s) > 0
}

func isAllZeroHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

// ExtractTraceIDFromTraceparent parses a W3C Trace Context traceparent header
// (version-traceid-parentid-traceflags) and returns the validated 32-char
// lowercase hex trace ID, or "" if absent or malformed.
func ExtractTraceIDFromTraceparent(header string) string {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "-")
	if len(parts) < 4 {
		return ""
	}
	version, traceID, parentID, flags := parts[0], parts[1], parts[2], parts[3]
	if len(version) != 2 || !isLowerHex(version) || version == "ff" {
		return ""
	}
	if version == "00" && len(parts) != 4 {
		return ""
	}
	if len(traceID) != 32 || !isLowerHex(traceID) || isAllZeroHex(traceID) {
		return ""
	}
	if len(parentID) != 16 || !isLowerHex(parentID) || isAllZeroHex(parentID) {
		return ""
	}
	if len(flags) != 2 || !isLowerHex(flags) {
		return ""
	}
	return traceID
}

func RequestId() func(c *gin.Context) {
	return func(c *gin.Context) {
		id := common.NewRequestId()
		c.Set(common.RequestIdKey, id)
		ctx := context.WithValue(c.Request.Context(), common.RequestIdKey, id)
		if traceID := ExtractTraceIDFromTraceparent(c.GetHeader("traceparent")); traceID != "" {
			c.Set(common.TraceIdKey, traceID)
			ctx = context.WithValue(ctx, common.TraceIdKey, traceID)
		}
		c.Request = c.Request.WithContext(ctx)
		c.Header(common.RequestIdKey, id)
		c.Next()
	}
}
