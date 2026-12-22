package system

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// BrandSettings belongs to the site, independently of console palette changes.
type BrandSettings struct {
	LoginLogo   string `json:"login_logo"`
	ConsoleLogo string `json:"console_logo"`
	ConsoleDark string `json:"console_dark"`
	CompactLogo string `json:"compact_logo"`
	CompactDark string `json:"compact_dark"`
	LogoSize    int    `json:"logo_size"`
	ShowFooter  bool   `json:"show_footer"`
	Footer      string `json:"footer"`
}

func parseBrand(raw string) *BrandSettings {
	var b BrandSettings
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || b.LogoSize < 10 || b.LogoSize > 100 || utf8.RuneCountInString(b.Footer) > 4096 || strings.ContainsRune(b.Footer, 0) {
		return nil
	}
	if !validImages(b.LoginLogo, b.ConsoleLogo, b.ConsoleDark, b.CompactLogo, b.CompactDark) {
		return nil
	}
	return &b
}

func validImages(images ...string) bool {
	for _, src := range images {
		if src != "" && (!validMenuURL(src) || strings.HasPrefix(src, "#")) {
			return false
		}
	}
	return true
}

// SiteInfo contains only public fields. Never include console-only settings.
type SiteInfo struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Logo     string `json:"logo"`
	DarkLogo string `json:"dark_logo"`
	Favicon  string `json:"favicon"`
}

func parseSiteInfo(raw string) *SiteInfo {
	var v SiteInfo
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&v) != nil || !validText(v.Title, 80) || strings.TrimSpace(v.Title) == "" ||
		(v.Subtitle != "" && !validText(v.Subtitle, 160)) || !validImages(v.Logo, v.DarkLogo, v.Favicon) {
		return nil
	}
	return &v
}

func (p SettingsService) SiteInfo(ctx context.Context) *SiteInfo {
	if p.themes == nil {
		return nil
	}
	raw, err := p.themes.Get(ctx, "site")
	if err != nil {
		return nil
	}
	return parseSiteInfo(raw)
}

func (p SettingsService) Brand(ctx context.Context) *BrandSettings {
	if p.themes == nil {
		return nil
	}
	raw, err := p.themes.Get(ctx, "brand")
	if err != nil {
		return nil
	}
	return parseBrand(raw)
}
