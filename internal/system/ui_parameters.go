package system

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode"
)

const (
	UIAppNameKey         = "ui.app_name"
	UIDefaultPageSizeKey = "ui.default_page_size"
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

func (p Parameters) UISettings(ctx context.Context) UISettings {
	settings := UISettings{AppName: "Zelior", DefaultPageSize: 10}
	if value, err := p.String(ctx, UIAppNameKey); err == nil {
		settings.AppName = value
	}
	if size, err := p.Int(ctx, UIDefaultPageSizeKey); err == nil {
		settings.DefaultPageSize = int(size)
	}
	settings.Theme = p.themeSettings(ctx)
	return settings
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
	case HomeThemeKey:
		if kind != "JSON" || parseHomeTheme(value) == nil {
			return ErrParameterValue
		}
	case UIThemeKey:
		if kind != "JSON" || parseThemeSettings(value) == nil {
			return ErrParameterValue
		}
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
