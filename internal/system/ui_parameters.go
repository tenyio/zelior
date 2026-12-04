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
	AppName         string `json:"app_name"`
	DefaultPageSize int    `json:"default_page_size"`
}

func (p Parameters) UISettings(ctx context.Context) UISettings {
	settings := UISettings{AppName: "Zelior", DefaultPageSize: 10}
	if value, kind, err := p.Value(ctx, UIAppNameKey); err == nil && validateParameter(UIAppNameKey, kind, value) == nil {
		settings.AppName = value
	}
	if value, kind, err := p.Value(ctx, UIDefaultPageSizeKey); err == nil && validateParameter(UIDefaultPageSizeKey, kind, value) == nil {
		settings.DefaultPageSize, _ = strconv.Atoi(value)
	}
	return settings
}

func validateParameter(key, kind, value string) error {
	if !validParameterValue(kind, value) {
		return ErrParameterValue
	}
	switch key {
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
