package system

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode"

	"zelior/internal/settings"
)

const (
	UIAppNameKey         = settings.UIAppNameKey
	UIDefaultPageSizeKey = settings.UIDefaultPageSizeKey
)

var (
	ErrUIAppName  = errors.New("invalid UI application name")
	ErrUIPageSize = errors.New("invalid UI page size")
)

type UISettings struct {
	Theme           *ThemeSettings `json:"theme,omitempty"`
	AppName         string         `json:"app_name"`
	DefaultPageSize int            `json:"default_page_size"`
}

func (p SettingsService) UISettings(ctx context.Context) UISettings {
	out := UISettings{AppName: "Zelior", DefaultPageSize: 10}
	if p.runtime != nil {
		if basic, err := p.runtime.Get(ctx, settings.Basic); err == nil {
			out.AppName = basic.AppName
			out.DefaultPageSize = basic.PageSize
		}
	}
	out.Theme = p.themeSettings(ctx)
	return out
}

func validateParameter(key, kind, value string) error {
	if !validParameterValue(kind, value) {
		return ErrParameterValue
	}
	switch key {
	case ReservedNames:
		if kind != "STRING" {
			return ErrParameterValue
		}
	case RegistrationOpen, RegisterEnabled, SMSLoginEnabled, SMSRegisterEnabled, SMSRecoverEnabled:
		if kind != "BOOLEAN" || (value != "true" && value != "false") {
			return ErrParameterValue
		}
	case RegisterRole:
		if kind != "STRING" || value == "" || value == "SUPER_ADMIN" || strings.TrimSpace(value) != value || len(value) > 64 {
			return ErrParameterValue
		}
	case CodeTTL, CodeInterval:
		n, err := strconv.Atoi(value)
		if kind != "INTEGER" || err != nil || key == CodeTTL && (n < 60 || n > 900) || key == CodeInterval && (n < 30 || n > 300) {
			return ErrParameterValue
		}
	case HomeThemeKey, UIThemeKey:
		return ErrThemeConfig
	case UIAppNameKey:
		if kind != "STRING" || !validParameterText(value, 40) || value == "" ||
			value != strings.TrimSpace(value) || strings.ContainsFunc(value, unicode.IsControl) {
			return ErrUIAppName
		}
	case UIDefaultPageSizeKey:
		size, err := strconv.Atoi(value)
		if kind != "INTEGER" || err != nil || size < 10 || size > 50 || size%10 != 0 {
			return ErrUIPageSize
		}
	}
	return nil
}
