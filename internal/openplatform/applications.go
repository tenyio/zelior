package openplatform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"maps"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
)

const ManagePermission = "open:application:manage"
const SaveApplicationOperation = "open:application:save"
const DeleteApplicationOperation = "open:application:delete"
const SaveClientOperation = "open:client:save"
const RotateClientOperation = "open:client:rotate"
const RevokeGrantOperation = "open:grant:revoke"
const DeleteClientOperation = "open:client:delete"

var supportedScopes = []string{"openid", "profile"}

var (
	ErrInvalid  = errors.New("invalid application or client configuration")
	ErrNotFound = errors.New("application, client or grant not found")
	ErrConflict = errors.New("name or version conflict")
)

type Registry struct {
	DB          *gorm.DB
	Development bool
}

type Application struct {
	ID      int64    `json:"id,string"`
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Version int64    `json:"version"`
	Clients []Client `json:"clients" gorm:"-"`
}

type ApplicationInput struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Version int64  `json:"version"`
}

type Client struct {
	ID            int64  `json:"id,string"`
	ApplicationID int64  `json:"application_id,string"`
	ClientID      string `json:"client_id"`
	Version       int64  `json:"version"`
	SecretDigest  string `json:"-"`
	AppName       string `json:"-" gorm:"->;-:migration"`
	ClientInput
}

type ClientInput struct {
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Enabled      bool     `json:"enabled"`
	RedirectURIs []string `json:"redirect_uris" gorm:"serializer:json;type:jsonb"`
	Origins      []string `json:"origins" gorm:"serializer:json;type:jsonb"`
	Scopes       []string `json:"scopes" gorm:"serializer:json;type:jsonb"`
	Dictionaries []string `json:"dictionaries" gorm:"serializer:json;type:jsonb"`
}

type ClientChange struct {
	ClientInput
	Version int64 `json:"version"`
}

type ClientResult struct {
	Client
	ClientSecret string `json:"client_secret,omitempty"`
}

func (Client) TableName() string { return "open_client" }

type GrantView struct {
	ID        int64     `json:"id,string"`
	Username  string    `json:"username"`
	Scopes    string    `json:"scopes"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Audit struct {
	Actor     auth.Account
	RequestID string
}

func (r Registry) List(ctx context.Context, actor auth.Account, page, size int, keyword, status string) ([]Application, int64, error) {
	rows := make([]Application, 0)
	var total int64
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireAdmin(tx, actor); err != nil {
			return err
		}
		query := tx.Table("open_application")
		if keyword != "" {
			query = query.Where("strpos(lower(name), lower(?)) > 0", keyword)
		}
		if status != "" {
			query = query.Where("enabled = ?", status == "ENABLED")
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		if err := query.Order("id").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
			return err
		}
		ids := make([]int64, len(rows))
		for i := range rows {
			ids[i] = rows[i].ID
			rows[i].Clients = []Client{}
		}
		var clients []Client
		if err := tx.Where("application_id IN ?", ids).Order("id").Find(&clients).Error; err != nil {
			return err
		}
		for _, client := range clients {
			i, found := slices.BinarySearch(ids, client.ApplicationID)
			if found {
				rows[i].Clients = append(rows[i].Clients, client)
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return rows, total, err
}

func (r Registry) SaveApplication(ctx context.Context, audit Audit, id int64, in ApplicationInput) (Application, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !validName(in.Name) {
		return Application{}, ErrInvalid
	}
	row := Application{Name: in.Name, Enabled: in.Enabled, Clients: []Client{}}
	err := r.change(ctx, audit, func(tx *gorm.DB) error {
		if id == 0 {
			row.Version = 1
			if err := tx.Table("open_application").Create(&row).Error; err != nil {
				return err
			}
		} else {
			if err := findApplication(tx, id, &row); err != nil {
				return err
			}
			if row.Version != in.Version {
				return ErrConflict
			}
			if err := updateApplication(tx, &row, in.Name, in.Enabled); err != nil {
				return err
			}
		}
		return record(tx, audit, SaveApplicationOperation, "OPEN_APPLICATION", row.ID)
	})
	return row, err
}

func updateApplication(tx *gorm.DB, row *Application, name string, enabled bool) error {
	id := row.ID
	wasEnabled := row.Enabled
	row.Name, row.Enabled, row.Version = name, enabled, row.Version+1
	if err := tx.Table("open_application").Save(row).Error; err != nil {
		return err
	}
	if wasEnabled && !enabled {
		if err := tx.Exec(`UPDATE open_grant SET revoked = true WHERE NOT revoked AND client_id IN
					(SELECT id FROM open_client WHERE application_id = ?)`, id).Error; err != nil {
			return err
		}
		// Invalidate pending browser flows and authorization codes, including Redis entries.
		if err := tx.Exec("UPDATE open_client SET version = version + 1 WHERE application_id = ?", id).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r Registry) DeleteApplication(ctx context.Context, audit Audit, id, version int64) error {
	return r.BatchDelete(ctx, audit.Actor, audit.RequestID, map[int64]int64{id: version})
}

func (r Registry) BatchDelete(ctx context.Context, actor auth.Account, requestID string, versions map[int64]int64) error {
	return r.changeApplications(ctx, Audit{Actor: actor, RequestID: requestID}, versions, nil)
}

func (r Registry) BatchStatus(ctx context.Context, actor auth.Account, requestID string, versions map[int64]int64, status string) error {
	enabled := status == "ENABLED"
	return r.changeApplications(ctx, Audit{Actor: actor, RequestID: requestID}, versions, &enabled)
}

func (r Registry) changeApplications(ctx context.Context, audit Audit, versions map[int64]int64, enabled *bool) error {
	return r.change(ctx, audit, func(tx *gorm.DB) error {
		for _, id := range slices.Sorted(maps.Keys(versions)) {
			var app Application
			if err := findApplication(tx, id, &app); err != nil {
				return err
			}
			if app.Version != versions[id] {
				return ErrConflict
			}
			operation := DeleteApplicationOperation
			if enabled == nil {
				if err := tx.Table("open_application").Delete(&app).Error; err != nil {
					return err
				}
			} else {
				if app.Enabled == *enabled {
					continue
				}
				operation = SaveApplicationOperation
				if err := updateApplication(tx, &app, app.Name, *enabled); err != nil {
					return err
				}
			}
			if err := record(tx, audit, operation, "OPEN_APPLICATION", id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Registry) SaveClient(ctx context.Context, audit Audit, appID, id int64, in ClientChange) (ClientResult, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !r.validClient(&in.ClientInput) {
		return ClientResult{}, ErrInvalid
	}
	var row Client
	var secret string
	err := r.change(ctx, audit, func(tx *gorm.DB) error {
		var app Application
		if err := findApplication(tx, appID, &app); err != nil {
			return err
		}
		if id == 0 {
			var count int64
			if err := tx.Model(&Client{}).Where("application_id = ?", appID).Count(&count).Error; err != nil {
				return err
			}
			if count >= 25 {
				return ErrInvalid
			}
			row = Client{ApplicationID: appID, ClientID: "zc_" + rand.Text(), Version: 1, ClientInput: in.ClientInput}
			if in.Kind == "WEB" {
				secret = rand.Text()
				row.SecretDigest = digest(secret)
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else {
			if err := findClient(tx, appID, id, &row); err != nil {
				return err
			}
			if row.Version != in.Version {
				return ErrConflict
			}
			if row.Kind != in.Kind {
				return ErrInvalid
			}
			reset := !in.Enabled || !slices.Equal(row.Scopes, in.Scopes)
			row.ClientInput, row.Version = in.ClientInput, row.Version+1
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
			if reset {
				if err := tx.Exec("UPDATE open_grant SET revoked = true WHERE client_id = ? AND NOT revoked", row.ID).Error; err != nil {
					return err
				}
				if err := tx.Exec("DELETE FROM open_consent WHERE client_id = ?", row.ID).Error; err != nil {
					return err
				}
			}
		}
		if err := bumpApplicationVersion(tx, appID); err != nil {
			return err
		}
		return record(tx, audit, SaveClientOperation, "OPEN_CLIENT", row.ID)
	})
	return ClientResult{Client: row, ClientSecret: secret}, err
}

func (r Registry) DeleteClient(ctx context.Context, audit Audit, appID, id, version int64) error {
	return r.change(ctx, audit, func(tx *gorm.DB) error {
		var app Application
		if err := findApplication(tx, appID, &app); err != nil {
			return err
		}
		var client Client
		if err := findClient(tx, appID, id, &client); err != nil {
			return err
		}
		if client.Version != version {
			return ErrConflict
		}
		// Foreign keys remove only this client's consents, grants and tokens.
		if err := tx.Delete(&client).Error; err != nil {
			return err
		}
		if err := bumpApplicationVersion(tx, appID); err != nil {
			return err
		}
		return record(tx, audit, DeleteClientOperation, "OPEN_CLIENT", id)
	})
}

func (r Registry) Rotate(ctx context.Context, audit Audit, appID, id, version int64) (ClientResult, error) {
	var row Client
	secret := rand.Text()
	err := r.change(ctx, audit, func(tx *gorm.DB) error {
		var app Application
		if err := findApplication(tx, appID, &app); err != nil {
			return err
		}
		if err := findClient(tx, appID, id, &row); err != nil {
			return err
		}
		if row.Version != version {
			return ErrConflict
		}
		if row.Kind != "WEB" {
			return ErrInvalid
		}
		row.Version++
		row.SecretDigest = digest(secret)
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if err := bumpApplicationVersion(tx, appID); err != nil {
			return err
		}
		return record(tx, audit, RotateClientOperation, "OPEN_CLIENT", row.ID)
	})
	return ClientResult{Client: row, ClientSecret: secret}, err
}

func (r Registry) Grants(ctx context.Context, actor auth.Account, clientID, after int64) ([]GrantView, error) {
	tx := r.DB.WithContext(ctx)
	if err := requireAdmin(tx, actor); err != nil {
		return nil, err
	}
	rows := make([]GrantView, 0)
	err := tx.Raw(`SELECT g.id, u.username, g.scopes, g.created_at, g.expires_at FROM open_grant g
		JOIN sys_user u ON u.id = g.user_id WHERE g.client_id = ? AND g.id > ? AND NOT g.revoked AND g.expires_at > now()
		AND u.status = 'ENABLED' AND u.activation_code_hash IS NULL AND u.session_version = g.session_version
		ORDER BY g.id LIMIT 50`, clientID, after).Scan(&rows).Error
	return rows, err
}

func (r Registry) RevokeGrant(ctx context.Context, audit Audit, clientID, grantID int64) error {
	return r.change(ctx, audit, func(tx *gorm.DB) error {
		result := tx.Exec("UPDATE open_grant SET revoked = true WHERE id = ? AND client_id = ?", grantID, clientID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		return record(tx, audit, RevokeGrantOperation, "OPEN_GRANT", grantID)
	})
}

func findApplication(tx *gorm.DB, id int64, row *Application) error {
	return registryError(tx.Table("open_application").Clauses(clause.Locking{Strength: "UPDATE"}).Take(row, id).Error)
}

func bumpApplicationVersion(tx *gorm.DB, id int64) error {
	return tx.Exec("UPDATE open_application SET version = version + 1 WHERE id = ?", id).Error
}

func findClient(tx *gorm.DB, appID, id int64, row *Client) error {
	return registryError(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("application_id = ?", appID).Take(row, id).Error)
}

func (r Registry) change(ctx context.Context, audit Audit, fn func(*gorm.DB) error) error {
	return registryError(r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.LockPolicyShared(tx); err != nil {
			return err
		}
		if err := requireAdmin(tx, audit.Actor); err != nil {
			return err
		}
		return fn(tx)
	}))
}

func requireAdmin(tx *gorm.DB, actor auth.Account) error {
	var allowed bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM sys_user u JOIN sys_user_role ur ON ur.user_id = u.id
		JOIN sys_role r ON r.id = ur.role_id WHERE u.id = ? AND u.session_version = ? AND u.status = 'ENABLED'
		AND u.activation_code_hash IS NULL AND r.code = 'SUPER_ADMIN' AND r.status = 'ENABLED')`,
		actor.ID, actor.SessionVersion).Row().Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return auth.ErrForbidden
	}
	return nil
}

func record(tx *gorm.DB, audit Audit, operation, target string, id int64) error {
	return tx.Exec(`INSERT INTO sys_operation_log (request_id, actor_id, operation_code, target_type, target_id, result, duration_ms)
		VALUES (?, ?, ?, ?, ?, 'SUCCESS', 0)`, audit.RequestID, audit.Actor.ID, operation, target, id).Error
}

func registryError(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return ErrNotFound
	case errors.As(err, &pg) && pg.Code == "23505":
		return ErrConflict
	default:
		return err
	}
}

func validName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 100 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (r Registry) validClient(in *ClientInput) bool {
	if !validName(in.Name) || !slices.Contains([]string{"DESKTOP", "WEB", "SPA"}, in.Kind) ||
		len(in.RedirectURIs) == 0 || !validList(&in.RedirectURIs, 10, func(value string) bool {
		return validRedirect(value, in.Kind, r.Development)
	}) || !validList(&in.Origins, 10, func(value string) bool { return validOrigin(value, r.Development) }) ||
		(in.Kind == "SPA") != (len(in.Origins) > 0) || !validList(&in.Scopes, len(supportedScopes), validScope) ||
		!slices.Contains(in.Scopes, "openid") || len(in.Dictionaries) != 0 {
		return false
	}
	in.Dictionaries = []string{}
	if in.Kind == "SPA" {
		for _, redirect := range in.RedirectURIs {
			u, _ := url.Parse(redirect)
			if !slices.Contains(in.Origins, u.Scheme+"://"+u.Host) {
				return false
			}
		}
	}
	return true
}

func validList(values *[]string, maxSize int, valid func(string) bool) bool {
	if len(*values) > maxSize {
		return false
	}
	seen := make(map[string]bool, len(*values))
	normalized := make([]string, 0, len(*values))
	for _, value := range *values {
		value = strings.TrimSpace(value)
		if !valid(value) || seen[value] {
			return false
		}
		seen[value] = true
		normalized = append(normalized, value)
	}
	slices.Sort(normalized)
	*values = normalized
	return true
}

func validScope(value string) bool {
	return slices.Contains(supportedScopes, value)
}

func validOrigin(value string, development bool) bool {
	u := parseHTTP(value)
	return u != nil && u.Path == "" && u.Scheme+"://"+u.Host == value && allowedScheme(u, development)
}

func validRedirect(value, kind string, development bool) bool {
	u := parseHTTP(value)
	if u == nil || u.Path == "" {
		return false
	}
	if kind == "DESKTOP" {
		return u.Scheme == "http" && (u.Host == "127.0.0.1" || u.Host == "[::1]")
	}
	return allowedScheme(u, development)
}

func parseHTTP(value string) *url.URL {
	if len(value) > 1024 || strings.ContainsAny(value, "?#\\ \t\r\n") {
		return nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") ||
		(u.Scheme != "http" && u.Scheme != "https") ||
		u.Scheme+"://"+u.Host+u.EscapedPath() != value {
		return nil
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return nil
		}
	}
	return u
}

func allowedScheme(u *url.URL, dev bool) bool {
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || (dev && (u.Hostname() == "localhost" || ip.IsLoopback()))
}

func (c Client) allowsRedirect(value string) bool {
	if c.Kind != "DESKTOP" {
		return slices.Contains(c.RedirectURIs, value)
	}
	u := parseHTTP(value)
	if u == nil || u.Scheme != "http" || u.Port() == "" {
		return false
	}
	host := strings.TrimSuffix(u.Host, ":"+u.Port())
	return slices.Contains(c.RedirectURIs, "http://"+host+u.EscapedPath())
}

func digest(value string) string {
	hash := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}
