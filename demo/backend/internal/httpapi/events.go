package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) events(c *gin.Context) {
	sub, code := s.observer.Subscribe()
	if code != "" {
		writeError(c, code)
		return
	}
	defer sub.Close()
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(c.Writer)
	write := func(data []byte) bool {
		// A socket stalled in Write must not outlive cancellation or shutdown.
		if err := controller.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil && err != http.ErrNotSupported {
			return false
		}
		if _, err := c.Writer.Write(data); err != nil {
			return false
		}
		return controller.Flush() == nil
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		if c.Request.Context().Err() != nil {
			return
		}
		select {
		case <-c.Request.Context().Done():
			return
		case packet, ok := <-sub.C:
			if !ok {
				return
			}
			if !write(packet) {
				return
			}
		case <-heartbeat.C:
			if !write([]byte(": heartbeat\n\n")) {
				return
			}
		}
	}
}
