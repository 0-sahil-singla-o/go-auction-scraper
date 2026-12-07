package scheduler

import (
	"sync"
	"time"
)

// Heartbeat tracks the last forward-progress timestamp so the watchdog can detect stalled cycles.
type Heartbeat struct {
	mu           sync.RWMutex
	lastActivity time.Time
	lastAction   string
}

// NewHeartbeat initializes a Heartbeat at the current time.
func NewHeartbeat() *Heartbeat {
	return &Heartbeat{
		lastActivity: time.Now(),
		lastAction:   "initialized",
	}
}

// Record updates the heartbeat timestamp and latest action description.
func (h *Heartbeat) Record(action string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastActivity = time.Now()
	h.lastAction = action
}

// Status returns how long the pipeline has been idle and its last recorded action.
func (h *Heartbeat) Status() (idle time.Duration, lastAction string, lastActivity time.Time) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return time.Since(h.lastActivity), h.lastAction, h.lastActivity
}
