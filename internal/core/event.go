package core

import (
	"sync"

	"netease/internal/model"
)

// EventBus fans events out to subscribers by type. Channels are buffered and
// dropped (not blocked) when a subscriber falls behind.
type EventBus struct {
	mu   sync.Mutex
	subs map[model.EventType][]chan model.Event
}

// NewEventBus returns an empty EventBus.
func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[model.EventType][]chan model.Event)}
}

// Subscribe registers a channel for the given event type.
func (b *EventBus) Subscribe(t model.EventType) <-chan model.Event {
	ch := make(chan model.Event, 64)
	b.mu.Lock()
	b.subs[t] = append(b.subs[t], ch)
	b.mu.Unlock()
	return ch
}

// Publish delivers an event to all subscribers of its type.
func (b *EventBus) Publish(ev model.Event) {
	b.mu.Lock()
	chans := b.subs[ev.Type]
	b.mu.Unlock()
	for _, ch := range chans {
		select {
		case ch <- ev:
		default:
		}
	}
}
