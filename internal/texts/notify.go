package texts

import (
	"sync"
	"time"
)

type Notifier struct {
	mu      sync.Mutex
	ch      chan struct{}
	version uint64
}

func NewNotifier() *Notifier {
	return &Notifier{ch: make(chan struct{}), version: uint64(time.Now().UnixMilli())}
}

func (n *Notifier) Changed() <-chan struct{} {
	n.mu.Lock()
	defer n.mu.Unlock()

	return n.ch
}

func (n *Notifier) Version() (uint64, <-chan struct{}) {
	n.mu.Lock()
	defer n.mu.Unlock()

	return n.version, n.ch
}

func (n *Notifier) Notify() {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.version++
	close(n.ch)
	n.ch = make(chan struct{})
}
