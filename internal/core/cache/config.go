package cache

import (
	"log/slog"

	"github.com/redis/go-redis/v9"
)

// Backend is selected once at startup and shared by the business caches.
// The zero value selects process-local memory.
type Backend struct {
	Redis  *redis.Client
	Prefix string
	Log    *slog.Logger
}
