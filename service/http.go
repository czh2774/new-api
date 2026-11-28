package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"

	"github.com/gin-gonic/gin"
)

func CloseResponseBodyGracefully(httpResponse *http.Response) {
	if httpResponse == nil || httpResponse.Body == nil {
		return
	}
	err := httpResponse.Body.Close()
	if err != nil {
		common.SysError("failed to close response body: " + err.Error())
	}
}

const maxUpstreamRequestIDLen = 128

var upstreamRequestIDHeaders = []string{
	common.RequestIdKey,
	"X-Generation-Id",
	"X-Ds-Trace-Id",
	"X-Request-Id",
	"Openai-Request-Id",
	"Request-Id",
}

// SanitizeUpstreamRequestID validates a bounded single-token upstream
// correlation ID (printable non-whitespace ASCII, no commas, <=128 bytes).
func SanitizeUpstreamRequestID(raw string) string {
	id := strings.TrimSpace(raw)
	if len(id) == 0 || len(id) > maxUpstreamRequestIDLen {
		return ""
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if b <= 0x20 || b >= 0x7f || b == ',' {
			return ""
		}
	}
	return id
}

// CaptureUpstreamRequestID stores a sanitized upstream correlation ID on the
// Gin context when no higher-priority upstream ID has been captured yet.
func CaptureUpstreamRequestID(c *gin.Context, raw string) {
	if c == nil || c.GetString(common.UpstreamRequestIdKey) != "" {
		return
	}
	if id := SanitizeUpstreamRequestID(raw); id != "" {
		c.Set(common.UpstreamRequestIdKey, id)
	}
}

// ExtractUpstreamRequestID extracts the highest-priority bounded upstream
// request or trace identifier across official provider response headers.
func ExtractUpstreamRequestID(headers http.Header) string {
	if headers == nil {
		return ""
	}
	for _, name := range upstreamRequestIDHeaders {
		if id := SanitizeUpstreamRequestID(headers.Get(name)); id != "" {
			return id
		}
	}
	return ""
}

// ShouldCopyUpstreamHeader checks whether a given upstream response header
// should be copied to the client response. It returns false for Content-Length
// (managed separately), Server-Timing (gateway owns supplier-neutral timing),
// and X-Oneapi-Request-Id (to preserve the local instance ID). Official
// upstream request/trace IDs are also captured into the Gin context for logging.
func ShouldCopyUpstreamHeader(c *gin.Context, k string, v []string) bool {
	if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Server-Timing") {
		return false
	}
	if strings.EqualFold(k, common.RequestIdKey) {
		if c != nil && len(v) > 0 {
			if id := SanitizeUpstreamRequestID(v[0]); id != "" {
				c.Set(common.UpstreamRequestIdKey, id)
			}
		}
		return false
	}
	if c != nil && len(v) > 0 && c.GetString(common.UpstreamRequestIdKey) == "" {
		for _, name := range upstreamRequestIDHeaders[1:] {
			if strings.EqualFold(k, name) {
				if id := SanitizeUpstreamRequestID(v[0]); id != "" {
					c.Set(common.UpstreamRequestIdKey, id)
				}
				break
			}
		}
	}
	return true
}

func IOCopyBytesGracefully(c *gin.Context, src *http.Response, data []byte) {
	if c.Writer == nil {
		return
	}

	body := io.NopCloser(bytes.NewBuffer(data))

	// We shouldn't set the header before we parse the response body, because the parse part may fail.
	// And then we will have to send an error response, but in this case, the header has already been set.
	// So the httpClient will be confused by the response.
	// For example, Postman will report error, and we cannot check the response at all.
	if src != nil {
		for k, v := range src.Header {
			if !ShouldCopyUpstreamHeader(c, k, v) {
				continue
			}
			c.Writer.Header().Set(k, v[0])
		}
	}

	// set Content-Length header manually BEFORE calling WriteHeader
	c.Writer.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))

	// Write header with status code (this sends the headers)
	if src != nil {
		c.Writer.WriteHeader(src.StatusCode)
	} else {
		c.Writer.WriteHeader(http.StatusOK)
	}

	_, err := io.Copy(c.Writer, body)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("failed to copy response body: %s", err.Error()))
	}
	c.Writer.Flush()
}
