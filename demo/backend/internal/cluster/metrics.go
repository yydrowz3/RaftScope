package cluster

import (
	"sync"
	"time"

	"kvserver-demo/internal/api"
)

const metricsWindow = 5 * time.Second

type completion struct {
	time      time.Time
	succeeded bool
}

// operationWindow counts logical completions independently of the recent log.
// Its zero value is ready to use. Times retain Go's monotonic clock component.
type operationWindow struct {
	mu          sync.Mutex
	now         func() time.Time // Optional clock for deterministic tests.
	completions []completion
}

func (w *operationWindow) clock() time.Time {
	if w.now != nil {
		return w.now()
	}
	return time.Now()
}

// prune retains the rolling interval (now-5s, now]. Call with w.mu held.
func (w *operationWindow) prune(now time.Time) {
	cutoff := now.Add(-metricsWindow)
	first := 0
	for first < len(w.completions) && !w.completions[first].time.After(cutoff) {
		first++
	}
	if first > 0 {
		remaining := copy(w.completions, w.completions[first:])
		clear(w.completions[remaining:])
		w.completions = w.completions[:remaining]
		if remaining == 0 {
			w.completions = nil
		}
	}
}

func (w *operationWindow) record(succeeded bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clock()
	w.prune(now)
	w.completions = append(w.completions, completion{time: now, succeeded: succeeded})
}

func (w *operationWindow) snapshot() api.KVMetrics {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prune(w.clock())
	succeeded := 0
	for _, c := range w.completions {
		if c.succeeded {
			succeeded++
		}
	}
	seconds := metricsWindow.Seconds()
	return api.KVMetrics{WindowSeconds: seconds, CompletedQPS: float64(len(w.completions)) / seconds, SuccessQPS: float64(succeeded) / seconds}
}
