package auth

import (
	"context"
	"crypto/rand"
	"sync"
	"time"
	"zelior/internal/rediskey"
)

// A notification only wakes readers. Authorization always comes from PostgreSQL.
// One subscription per instance, never one Redis connection per browser.
type AccessEvents struct {
	id   string
	mu   sync.Mutex
	next chan struct{}
}

func NewAccessEvents() *AccessEvents { return &AccessEvents{id: rand.Text()} }

func (m *AccessEvents) Next() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.next == nil {
		m.next = make(chan struct{})
	}
	return m.next
}

func (m *AccessEvents) wake() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.next != nil {
		close(m.next)
		m.next = nil
	}
}

func (s *Service) ListenAccessChanges(ctx context.Context) {
	sub := s.Redis.Subscribe(ctx, rediskey.AccessChanges(s.Prefix))
	defer sub.Close()
	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			if msg.Payload != s.AccessEvents.id {
				s.AccessEvents.wake()
			}
		}
	}
}

func (s *Service) NotifyAccessChanges(ctx context.Context) {
	if s.AccessEvents == nil {
		return
	}
	s.AccessEvents.wake()
	// A missed notification is recovered by the next bounded read.
	publish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 250*time.Millisecond)
	defer cancel()
	_ = s.Redis.Publish(publish, rediskey.AccessChanges(s.Prefix), s.AccessEvents.id).Err()
}
