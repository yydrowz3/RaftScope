package httpapi

import (
	"net/http"
	"time"
)

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	sub, code := s.observer.Subscribe()
	if code != "" {
		writeError(w, code)
		return
	}
	defer sub.Close()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	write := func(data []byte) bool {
		// A socket stalled in Write must not outlive cancellation or shutdown.
		if err := controller.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil && err != http.ErrNotSupported {
			return false
		}
		if _, err := w.Write(data); err != nil {
			return false
		}
		return controller.Flush() == nil
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		if r.Context().Err() != nil {
			return
		}
		select {
		case <-r.Context().Done():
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
