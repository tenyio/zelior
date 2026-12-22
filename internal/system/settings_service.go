package system

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"zelior/internal/core/cache"
	"zelior/internal/settings"
)

const (
	SettingsRead   = "system:settings:read"
	SettingsUpdate = "system:settings:update"
)

var (
	ErrSettingVersion  = settings.ErrFieldVersion
	ErrSettingNotFound = errors.New("setting not found")
	ErrSettingFields   = errors.New("invalid settings fields")
	ErrSettingValue    = errors.New("invalid setting value")
)

// SettingsService owns the shared presentation caches and the management
// operations. Transactional policies always use settings.In(tx) directly.
type SettingsService struct {
	db      *gorm.DB
	themes  *cache.Cache[string, string]
	runtime *cache.Cache[string, settings.Runtime]
}

func NewSettingsService(ctx context.Context, db *gorm.DB, backend cache.Backend) SettingsService {
	return SettingsService{db: db, themes: newThemeCache(ctx, db, backend), runtime: newSettingsCache(ctx, db, backend)}
}

func (p SettingsService) ThemeCacheStats() cache.Stats    { return p.themes.Stats() }
func (p SettingsService) SettingsCacheStats() cache.Stats { return p.runtime.Stats() }

func (p SettingsService) Warm(ctx context.Context) error {
	for _, section := range []string{settings.Basic, settings.Verification} {
		if _, err := p.runtime.Get(ctx, section); err != nil {
			return err
		}
	}
	for _, scope := range []string{"home", "console", "brand", "site"} {
		if _, err := p.themes.Get(ctx, scope); err != nil && !errors.Is(err, ErrSettingNotFound) {
			return err
		}
	}

	return nil
}

func (p SettingsService) invalidateSettings(ctx context.Context, section string) {
	switch section {
	case settings.Basic, settings.Verification:
		_ = p.runtime.Invalidate(ctx, section)
	}
}

type VerificationTiming struct{ TTL, Interval int64 }

func (p SettingsService) Verification(ctx context.Context) (VerificationTiming, error) {
	v, err := p.runtime.Get(ctx, settings.Verification)
	return VerificationTiming{TTL: v.TTL, Interval: v.Interval}, err
}
