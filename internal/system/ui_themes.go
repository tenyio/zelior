package system

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"zelior/internal/settings"
)

const (
	UIThemeKey   = settings.UIThemeKey
	HomeThemeKey = settings.HomeThemeKey
)

type FooterInfo struct {
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
	Icon string `json:"icon,omitempty"`
}

type HomeExtension struct {
	CSS    string `json:"css,omitempty"`
	JS     string `json:"js,omitempty"`
	Header string `json:"header,omitempty"`
	Footer string `json:"footer,omitempty"`
}

var homeColor = regexp.MustCompile(`^([0-9]{1,3}(?:\.[0-9]{1,3})?)deg ([0-9]{1,3}(?:\.[0-9]{1,3})?)% ([0-9]{1,3}(?:\.[0-9]{1,3})?)%$`)

func validHomeColor(value string) bool {
	if value == "" {
		return true
	}
	parts := homeColor.FindStringSubmatch(value)
	if parts == nil {
		return false
	}
	for i, max := range []float64{360, 100, 100} {
		n, err := strconv.ParseFloat(parts[i+1], 64)
		if err != nil || n > max {
			return false
		}
	}
	return true
}

// HomeTheme contains only public presentation choices. Destinations and
// personal data are resolved for the signed-in viewer, never stored here.
type HomeTheme struct {
	Enabled         bool           `json:"enabled,omitempty"`
	Palette         string         `json:"palette"`
	Portrait        string         `json:"portrait"`
	Navigation      *bool          `json:"navigation"`
	Designer        string         `json:"designer"`
	Motion          *bool          `json:"motion"`
	Username        *bool          `json:"username"`
	Bio             *bool          `json:"bio"`
	Links           *bool          `json:"links"`
	Profile         *bool          `json:"profile"`
	Messages        *bool          `json:"messages"`
	Stellar         string         `json:"stellar,omitempty"`
	Satellite       string         `json:"satellite,omitempty"`
	Colorful        bool           `json:"colorful,omitempty"`
	AvatarBreathing bool           `json:"avatar_breathing,omitempty"`
	Footer          []FooterInfo   `json:"footer,omitempty"`
	Shortcuts       []FooterInfo   `json:"shortcuts,omitempty"`
	Extension       *HomeExtension `json:"extension,omitempty"`
}

func validFooterIcon(icon string) bool {
	// Link icons may be library names or canonical attachment paths.
	if validMenuIcon(icon) {
		return true
	}
	raw, err := url.PathUnescape(icon)
	return err == nil && ExistingAttachmentPath(raw) == icon
}

func parseHomeTheme(value string) *HomeTheme {
	// Previously saved themes may include the retired decorations. Do not
	// project these fields into the public response.
	var theme struct {
		HomeTheme
		Enabled *bool `json:"enabled"`
		Hills   *bool `json:"hills"`
		Icons   *bool `json:"icons"`
	}
	// Missing in legacy themes means off. An explicit null is not a switch value.
	theme.Enabled = new(bool)
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&theme) != nil || theme.Enabled == nil {
		return nil
	}
	theme.HomeTheme.Enabled = *theme.Enabled
	if theme.Navigation == nil && theme.Hills != nil && theme.Icons != nil {
		show := true
		theme.Navigation = &show
	}
	if !validParameterText(theme.Designer, 40) || strings.ContainsFunc(theme.Designer, unicode.IsControl) {
		return nil
	}
	theme.Designer = strings.TrimSpace(theme.Designer)
	if theme.Navigation == nil || theme.Motion == nil || theme.Username == nil || theme.Bio == nil || theme.Links == nil || theme.Profile == nil || theme.Messages == nil {
		return nil
	}
	if !validHomeColor(theme.Stellar) || !validHomeColor(theme.Satellite) || len(theme.Footer) > 12 {
		return nil
	}
	if len(theme.Shortcuts) > 6 {
		return nil
	}
	for i := range theme.Shortcuts {
		item := &theme.Shortcuts[i]
		item.Text = strings.TrimSpace(item.Text)
		item.URL = strings.TrimSpace(item.URL)
		if !validText(item.Text, 40) || !validMenuURL(item.URL) || !validFooterIcon(item.Icon) {
			return nil
		}
	}
	for i := range theme.Footer {
		item := &theme.Footer[i]
		item.Text = strings.TrimSpace(item.Text)
		item.URL = strings.TrimSpace(item.URL)
		if !validText(item.Text, 80) || !validFooterIcon(item.Icon) || (item.URL != "" && !validMenuURL(item.URL)) {
			return nil
		}
	}
	switch theme.Palette {
	case "mist", "mint", "peach", "cloud":
	default:
		return nil
	}
	switch theme.Portrait {
	case "small", "medium", "large":
	default:
		return nil
	}
	return &theme.HomeTheme
}

func (p SettingsService) HomeTheme(ctx context.Context) *HomeTheme {
	if p.themes == nil {
		return nil
	}
	value, err := p.themes.Get(ctx, "home")
	if err != nil {
		return nil
	}
	return parseHomeTheme(value)
}

type ThemeSettings struct {
	Console  ThemePolicy   `json:"console"`
	Personal ThemePolicy   `json:"personal"`
	Custom   []CustomTheme `json:"custom"`
}

type ThemePolicy struct {
	Appearance      string `json:"appearance"`
	Light           string `json:"light"`
	Dark            string `json:"dark"`
	AllowAppearance *bool  `json:"allow_appearance"`
	AllowTheme      *bool  `json:"allow_theme"`
}

type CustomTheme struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Base  string `json:"base"`
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

var (
	themeID    = regexp.MustCompile(`^custom-[a-z0-9-]{1,40}$`)
	themeColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func parseThemeSettings(value string) *ThemeSettings {
	var settings ThemeSettings
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&settings) != nil || settings.Custom == nil || len(settings.Custom) > 16 {
		return nil
	}
	ids := map[string]bool{"default": true, "graphite": true, "catppuccin": true, "flexoki": true}
	names := map[string]bool{"default": true, "graphite": true, "catppuccin": true, "flexoki": true}
	for _, theme := range settings.Custom {
		if !themeID.MatchString(theme.ID) || ids[theme.ID] || !ids[theme.Base] || strings.HasPrefix(theme.Base, "custom-") ||
			!themeColor.MatchString(theme.Light) || !themeColor.MatchString(theme.Dark) ||
			names[strings.ToLower(theme.Name)] || theme.Name == "" || !validParameterText(theme.Name, 32) || strings.TrimSpace(theme.Name) != theme.Name || strings.ContainsFunc(theme.Name, unicode.IsControl) {
			return nil
		}
		names[strings.ToLower(theme.Name)] = true
		ids[theme.ID] = true
	}
	for _, policy := range []ThemePolicy{settings.Console, settings.Personal} {
		if !ids[policy.Light] || !ids[policy.Dark] || policy.AllowAppearance == nil || policy.AllowTheme == nil {
			return nil
		}
		switch policy.Appearance {
		case "light", "dark", "system":
		default:
			return nil
		}
	}
	return &settings
}

// AuthTheme is the public projection. Never include theme names, IDs, the
// personal area or the rest of the catalog in anonymous responses.
type AuthTheme struct {
	Appearance      string      `json:"appearance"`
	AllowAppearance bool        `json:"allow_appearance"`
	Light           AuthPalette `json:"light"`
	Dark            AuthPalette `json:"dark"`
}

type AuthPalette struct {
	Base  string `json:"base"`
	Color string `json:"color,omitempty"`
}

func (p SettingsService) themeSettings(ctx context.Context) *ThemeSettings {
	if p.themes == nil {
		return nil
	}
	value, err := p.themes.Get(ctx, "console")
	if err != nil {
		return nil
	}
	return parseThemeSettings(value)
}

func (p SettingsService) AuthTheme(ctx context.Context) *AuthTheme {
	settings := p.themeSettings(ctx)
	if settings == nil {
		return nil
	}
	policy := settings.Console
	result := &AuthTheme{
		Appearance: policy.Appearance, AllowAppearance: *policy.AllowAppearance,
		Light: AuthPalette{Base: policy.Light}, Dark: AuthPalette{Base: policy.Dark},
	}
	for _, theme := range settings.Custom {
		if theme.ID == policy.Light {
			result.Light = AuthPalette{Base: theme.Base, Color: theme.Light}
		}
		if theme.ID == policy.Dark {
			result.Dark = AuthPalette{Base: theme.Base, Color: theme.Dark}
		}
	}
	return result
}
