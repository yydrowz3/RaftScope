package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// CORS shares the mutation Origin policy: an empty PUBLIC_ORIGIN allows all
// sources, while a configured origin must match exactly. Authentication remains
// mandatory for administrator requests in either mode.
func (s *Server) cors(c *gin.Context) {
	r := c.Request
	healthRead := r.URL.Path == "/healthz" && (r.Method == http.MethodGet || r.Method == http.MethodHead)
	if !healthRead && r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
		c.Next()
		return
	}
	c.Writer.Header().Add("Vary", "Origin")
	origin := r.Header.Get("Origin")
	allowed := origin != "" && s.auth.SameOrigin(r)
	if allowed {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
	}
	if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
		c.Next()
		return
	}
	c.Writer.Header().Add("Vary", "Access-Control-Request-Method")
	c.Writer.Header().Add("Vary", "Access-Control-Request-Headers")
	methodAllowed := false
	switch r.Header.Get("Access-Control-Request-Method") {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodDelete:
		methodAllowed = true
	}
	headersAllowed := true
	if requested := r.Header.Get("Access-Control-Request-Headers"); requested != "" {
		for _, header := range strings.Split(requested, ",") {
			switch strings.ToLower(strings.TrimSpace(header)) {
			case "content-type", "last-event-id":
			default:
				headersAllowed = false
			}
		}
	}
	if !allowed || !methodAllowed || !headersAllowed {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	c.Header("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, DELETE")
	c.Header("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID")
	c.AbortWithStatus(http.StatusNoContent)
}
