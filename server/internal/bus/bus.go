package bus

import "sync"

// Bus is an in-process fan-out for WebSocket messages.
type Bus struct {
	mu     sync.Mutex
	subs   map[int]chan map[string]any
	nextID int
}

func New() *Bus {
	return &Bus{subs: map[int]chan map[string]any{}}
}

// Subscribe returns a buffered channel and an unsubscribe function.
func (b *Bus) Subscribe() (<-chan map[string]any, func()) {
	ch := make(chan map[string]any, 128)
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subs[id] = ch
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		if c, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(c)
		}
		b.mu.Unlock()
	}
}

// Publish delivers a message without blocking the caller.
func (b *Bus) Publish(msg map[string]any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, ch := range b.subs {
		select {
		case ch <- msg:
		default:
			// A dropped invalidation could leave a removed card visible forever.
			// Disconnect lagging consumers so they fetch a fresh snapshot.
			delete(b.subs, id)
			close(ch)
		}
	}
}
