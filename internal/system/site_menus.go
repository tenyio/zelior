package system

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/settings"
)

const (
	SiteMenuList    = "content:menu:list"
	SiteMenuCreate  = "content:menu:create"
	SiteMenuUpdate  = "content:menu:update"
	SiteMenuPrimary = "content:menu:primary"
	SiteMenuDelete  = "content:menu:delete"
)

var (
	ErrContentInput   = errors.New("invalid site content")
	ErrContentVersion = settings.ErrVersion
	ErrContentUsed    = errors.New("storage in use")
	ErrStorage        = errors.New("storage unavailable")
	ErrContentMissing = errors.New("content not found")
)

type Content struct {
	DB      *gorm.DB
	Storage ObjectStore
}

func validText(s string, n int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= n && strings.IndexFunc(s, unicode.IsControl) < 0
}

func authorizeContent(tx *gorm.DB, a auth.Account, op string) error {
	if op == PersonalUpload {
		return auth.CheckAccount(tx, a)
	}
	return auth.Authorize(tx, a, op)
}

func (m Content) write(ctx context.Context, actor auth.Account, requestID, op, target string, run func(*gorm.DB) (int64, error)) error {
	start := time.Now()
	return m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := authorizeContent(tx, actor, op); err != nil {
			return err
		}
		id, err := run(tx)
		if err != nil {
			return err
		}
		return auditWrite(tx, requestID, actor.ID, op, target, id, start)
	})
}

type MenuEntry struct {
	Icon      string `json:"icon,omitempty"`
	ID        string `json:"id"`
	Parent    string `json:"parent"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	NewWindow bool   `json:"new_window"`
	Kind      string `json:"kind"`
}
type SiteMenu struct {
	ID        int64       `json:"id,string"`
	Name      string      `json:"name"`
	IsPrimary bool        `json:"is_primary"`
	Version   int64       `json:"version"`
	Items     []MenuEntry `json:"items" gorm:"serializer:json"`
}
type MenuInput struct {
	Name    string      `json:"name"`
	Items   []MenuEntry `json:"items"`
	Version int64       `json:"version"`
}

var entryIdentifier = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

var menuIconName = regexp.MustCompile("^[a-z][a-z0-9]*(-[a-z0-9]+)*$")

func validMenuIcon(value string) bool {
	return value == "" || (len(value) <= 48 && menuIconName.MatchString(value))
}

func validMenuURL(value string) bool {
	if !validText(value, 2048) || strings.ContainsAny(value, "\\ <>\"") {
		return false
	}
	if strings.HasPrefix(value, "#") {
		return true
	}
	link, err := url.Parse(value)
	if err != nil || link.User != nil {
		return false
	}
	if strings.HasPrefix(value, "/") {
		return !strings.HasPrefix(value, "//") && link.Host == ""
	}
	return (link.Scheme == "http" || link.Scheme == "https") && link.Hostname() != ""
}
func validateMenu(in *MenuInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if !validText(in.Name, 80) || in.Items == nil || len(in.Items) > 500 {
		return ErrContentInput
	}
	// A preorder traversal keeps siblings ordered and prevents cycles and orphans.
	stack := []string{""}
	seen := map[string]bool{}
	for i := range in.Items {
		w := &in.Items[i]
		w.Name = strings.TrimSpace(w.Name)
		w.URL = strings.TrimSpace(w.URL)
		if !entryIdentifier.MatchString(w.ID) || seen[w.ID] || !validText(w.Name, 100) || !validMenuURL(w.URL) {
			return ErrContentInput
		}
		if !validMenuIcon(w.Icon) {
			return ErrContentInput
		}
		if w.Kind != "link" && (w.Kind != "page" || !strings.HasPrefix(w.URL, "/")) {
			return ErrContentInput
		}
		for len(stack) > 0 && stack[len(stack)-1] != w.Parent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 || len(stack) > 8 {
			return ErrContentInput
		}
		stack = append(stack, w.ID)
		seen[w.ID] = true
	}
	return nil
}

func (m Content) SiteMenus(ctx context.Context, a auth.Account) ([]SiteMenu, error) {
	rows := []SiteMenu{}
	err := readAuthorized(m.DB, ctx, a, SiteMenuList, func(tx *gorm.DB) error {
		return tx.Table("site_menu").Order("is_primary DESC,id").Find(&rows).Error
	})
	return rows, err
}
func (m Content) Navigation(ctx context.Context) ([]MenuEntry, error) {
	var row SiteMenu
	err := m.DB.WithContext(ctx).Table("site_menu").Where("is_primary").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return []MenuEntry{}, nil
	}
	return row.Items, err
}

func (m Content) SaveMenu(ctx context.Context, a auth.Account, req, op string, id int64, in MenuInput) (int64, error) {
	err := m.write(ctx, a, req, op, "SITE_MENU", func(tx *gorm.DB) (int64, error) {
		if op == SiteMenuCreate || op == SiteMenuUpdate {
			if err := validateMenu(&in); err != nil {
				return 0, err
			}
		}
		raw, err := json.Marshal(in.Items)
		if err != nil {
			return 0, err
		}
		if op == SiteMenuCreate {
			err := tx.Raw("INSERT INTO site_menu(name,items) VALUES(?,?::jsonb) RETURNING id", in.Name, string(raw)).Row().Scan(&id)
			return id, err
		}
		if in.Version < 1 {
			return 0, ErrContentInput
		}
		var result *gorm.DB
		switch op {
		case SiteMenuPrimary:
			if err := tx.Exec("LOCK TABLE site_menu IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
				return 0, err
			}
			if err := tx.Exec("UPDATE site_menu SET is_primary=false,version=version+1 WHERE is_primary AND id<>?", id).Error; err != nil {
				return 0, err
			}
			result = tx.Exec("UPDATE site_menu SET is_primary=true,version=version+1 WHERE id=? AND version=?", id, in.Version)
		case SiteMenuUpdate:
			result = tx.Exec("UPDATE site_menu SET name=?,items=?::jsonb,version=version+1 WHERE id=? AND version=?", in.Name, string(raw), id, in.Version)
		case SiteMenuDelete:
			result = tx.Exec("DELETE FROM site_menu WHERE id=? AND version=?", id, in.Version)
		default:
			return 0, ErrContentInput
		}
		return id, affected(result)
	})
	return id, err
}
func affected(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrContentVersion
	}
	return nil
}
