package system

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
)

const (
	ParameterList   = "system:parameter:list"
	ParameterRead   = "system:parameter:read"
	ParameterCreate = "system:parameter:create"
	ParameterUpdate = "system:parameter:update"
	ParameterDelete = "system:parameter:delete"
)

var (
	ErrParameterNotFound = errors.New("parameter not found")
	ErrParameterKey      = errors.New("parameter key already exists")
	ErrParameterVersion  = errors.New("parameter version conflict")
	ErrParameterRequired = errors.New("required parameter cannot be deleted")
	ErrParameterValue    = errors.New("parameter value does not match its type")
	ErrParameterFields   = errors.New("invalid parameter fields")
	parameterKeyPattern  = regexp.MustCompile(`^[a-z][a-z0-9_-]*(\.[a-z0-9_-]+)*$`)
)

type Parameters struct {
	DB       *gorm.DB
	cache    *cache.Cache[string, parameterValue]
	themes   *cache.Cache[string, string]
	settings *cache.Cache[string, runtimeConfig]
}

func NewParameters(ctx context.Context, db *gorm.DB, backend cache.Backend) Parameters {
	return Parameters{DB: db, themes: newThemeCache(ctx, db, backend), settings: newSettingsCache(ctx, db, backend), cache: cache.MustNew(ctx, backend, cache.Config[string, parameterValue]{
		Namespace: "parameter", Key: func(key string) string { return key }, Immutable: true, NotFound: ErrParameterNotFound,
		// Optional system settings may not exist on a fresh installation.
		// Create, update and delete all invalidate this key after commit.
		Jitter: businessCacheJitter, NegativeTTL: 3 * time.Second,
		Load: func(ctx context.Context, key string) (parameterValue, error) {
			return readParameterValue(db.WithContext(ctx), key)
		},
		Validate: func(key string, v parameterValue) bool {
			return validateParameter(key, v.Type, v.Value) == nil
		},
	})}
}

func (p Parameters) CacheStats() cache.Stats      { return p.cache.Stats() }
func (p Parameters) ThemeCacheStats() cache.Stats { return p.themes.Stats() }

type Parameter struct {
	ID          int64     `json:"id,string"`
	Key         string    `json:"key"`
	ValueType   string    `json:"value_type"`
	Value       string    `json:"value"`
	Description string    `json:"description"`
	Required    bool      `json:"required"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ParameterQuery struct {
	Page, Size         int
	Keyword, ValueType string
}

type ParameterPatch struct {
	Version     int64
	Value       *string
	Description *string
}

type parameterValue struct {
	Value string `json:"value"`
	Type  string `json:"type"`
}

func readParameterValue(tx *gorm.DB, key string) (parameterValue, error) {
	var row Parameter
	// Custom cache misses use the unique key index without expanding the settings view.
	table := "sys_parameter"
	if settingSection(key) != "" {
		table = "parameter_catalog"
	}
	result := tx.Table(table).Select("value", "value_type").Where("key = ?", key).Limit(1).Find(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return parameterValue{}, ErrParameterNotFound
	}
	return parameterValue{Value: row.Value, Type: row.ValueType}, result.Error
}

func IsParameterType(valueType string) bool {
	switch valueType {
	case "STRING", "INTEGER", "BOOLEAN", "JSON":
		return true
	}
	return false
}

func validParameterText(value string, limit int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit && !strings.ContainsRune(value, 0)
}

func validParameterValue(valueType, value string) bool {
	if !validParameterText(value, 4096) {
		return false
	}
	switch valueType {
	case "STRING":
		return true
	case "INTEGER":
		_, err := strconv.ParseInt(value, 10, 64)
		return err == nil
	case "BOOLEAN":
		return value == "true" || value == "false"
	case "JSON":
		return json.Valid([]byte(value))
	}
	return false
}

func (p Parameters) List(ctx context.Context, account auth.Account, filters ParameterQuery) ([]Parameter, int64, error) {
	rows := make([]Parameter, 0)
	var total int64
	err := readAuthorized(p.DB, ctx, account, ParameterList, func(tx *gorm.DB) error {
		query := tx.Table("parameter_catalog")
		if filters.Keyword != "" {
			pattern := literalContains(filters.Keyword)
			query = query.Where("(key ILIKE ? ESCAPE '!' OR description ILIKE ? ESCAPE '!')", pattern, pattern)
		}
		if filters.ValueType != "" {
			query = query.Where("value_type = ?", filters.ValueType)
		}
		return readPage(query, "*", "id", filters.Page, filters.Size, &rows, &total)
	})
	return rows, total, err
}

func (p Parameters) Get(ctx context.Context, account auth.Account, id int64) (Parameter, error) {
	var row Parameter
	err := readAuthorized(p.DB, ctx, account, ParameterRead, func(tx *gorm.DB) error {
		return findParameter(tx.Where("id = ?", id), &row)
	})
	return row, err
}

// Value reads the current business configuration for an internal caller.
func (p Parameters) Value(ctx context.Context, key string) (value, valueType string, err error) {
	if key == HomeThemeKey || key == UIThemeKey || len(key) > 100 || !parameterKeyPattern.MatchString(key) {
		return "", "", ErrParameterFields
	}
	switch section := settingSection(key); section {
	case basicGroup, verificationGroup:
		v, err := p.settings.Get(ctx, section)
		if err != nil {
			return "", "", err
		}
		switch key {
		case UIAppNameKey:
			return v.AppName, "STRING", nil
		case UIDefaultPageSizeKey:
			return strconv.Itoa(v.PageSize), "INTEGER", nil
		case CodeTTL:
			return strconv.FormatInt(v.TTL, 10), "INTEGER", nil
		case CodeInterval:
			return strconv.FormatInt(v.Interval, 10), "INTEGER", nil
		}
	case "registration":
		result, err := readParameterValue(p.DB.WithContext(ctx), key)
		return result.Value, result.Type, err
	}
	result, err := p.cache.Get(ctx, key)
	return result.Value, result.Type, err
}

func (p Parameters) Warm(ctx context.Context) error {
	for _, section := range []string{basicGroup, verificationGroup} {
		if _, err := p.settings.Get(ctx, section); err != nil {
			return err
		}
	}
	for _, scope := range []string{"home", "console"} {
		if _, err := p.themes.Get(ctx, scope); err != nil && !errors.Is(err, ErrParameterNotFound) {
			return err
		}
	}
	return warmBusinessCache(ctx, p.DB.Table("sys_parameter").Select("id, key"), ErrParameterNotFound, func(ctx context.Context, key string) error {
		_, _, err := p.Value(ctx, key)
		return err
	})
}

func adminOnlyParameter(key string) bool {
	switch key {
	case RegistrationOpen, ReservedNames, UIThemeKey, HomeThemeKey, SMSLoginEnabled, SMSRegisterEnabled, SMSRecoverEnabled, RegisterEnabled, RegisterRole, CodeTTL, CodeInterval:
		return true
	}
	return false
}

func (p Parameters) Create(ctx context.Context, account auth.Account, requestID string, input Parameter) (Parameter, error) {
	var row Parameter
	start := time.Now()
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, account, ParameterCreate); err != nil {
			return err
		}
		if adminOnlyParameter(input.Key) {
			if err := protectAdministrator(tx, account.ID, account.ID, false); err != nil {
				return err
			}
		}
		if len(input.Key) > 100 || !parameterKeyPattern.MatchString(input.Key) || !IsParameterType(input.ValueType) ||
			!validParameterText(input.Description, 300) {
			return ErrParameterFields
		}
		if settingSection(input.Key) != "" {
			return ErrParameterKey
		}
		if err := validateParameter(input.Key, input.ValueType, input.Value); err != nil {
			return err
		}
		insert := tx.Raw(`INSERT INTO sys_parameter (key, value_type, value, description)
			VALUES (?, ?, ?, ?) ON CONFLICT (key) DO NOTHING RETURNING *`,
			input.Key, input.ValueType, input.Value, input.Description).Scan(&row)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected == 0 {
			return ErrParameterKey
		}
		return auditWrite(tx, requestID, account.ID, ParameterCreate, "PARAMETER", row.ID, start)
	})
	if err == nil {
		_ = p.cache.Invalidate(ctx, row.Key)
	}
	return row, err
}

func (p Parameters) Update(ctx context.Context, account auth.Account, requestID string, id int64, patch ParameterPatch) (Parameter, error) {
	var row Parameter
	start := time.Now()
	valueChanged := false
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockParameter(tx, account, ParameterUpdate, id, patch.Version, &row); err != nil {
			return err
		}
		changes := map[string]any{}
		if patch.Value != nil && *patch.Value != row.Value {
			if err := validateParameter(row.Key, row.ValueType, *patch.Value); err != nil {
				return err
			}
			changes["value"] = *patch.Value
			valueChanged = true
		}
		if patch.Description != nil && *patch.Description != row.Description {
			if !validParameterText(*patch.Description, 300) {
				return ErrParameterFields
			}
			changes["description"] = *patch.Description
		}
		if len(changes) == 0 {
			return nil
		}
		changes["version"] = gorm.Expr("version + 1")
		changes["updated_at"] = gorm.Expr("now()")
		if settingSection(row.Key) != "" {
			if err := writeBuiltin(tx, row, patch); err != nil {
				return err
			}
		} else if err := tx.Table("sys_parameter").Where("id = ?", id).Updates(changes).Error; err != nil {
			return err
		}
		if err := findParameter(tx.Where("id = ?", id), &row); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, ParameterUpdate, "PARAMETER", id, start)
	})
	if err == nil && valueChanged {
		if section := settingSection(row.Key); section != "" {
			p.invalidateSettings(ctx, section)
		} else {
			_ = p.cache.Invalidate(ctx, row.Key)
		}
	}
	return row, err
}

func (p Parameters) Delete(ctx context.Context, account auth.Account, requestID string, id, version int64) error {
	return p.BatchDelete(ctx, account, requestID, map[int64]int64{id: version})
}

func (p Parameters) BatchDelete(ctx context.Context, account auth.Account, requestID string, versions map[int64]int64) error {
	start := time.Now()
	var keys []string
	err := batchWrite(ctx, p.DB, account, ParameterDelete, versions, func(tx *gorm.DB, id, version int64) error {
		var row Parameter
		if err := lockParameterRow(tx, account, id, version, &row); err != nil {
			return err
		}
		if row.Required {
			return ErrParameterRequired
		}
		if err := tx.Exec("DELETE FROM sys_parameter WHERE id = ?", id).Error; err != nil {
			return err
		}
		keys = append(keys, row.Key)
		return auditWrite(tx, requestID, account.ID, ParameterDelete, "PARAMETER", id, start)
	})
	if err == nil {
		_ = p.cache.InvalidateMany(ctx, keys)
	}
	return err
}

func lockParameter(tx *gorm.DB, account auth.Account, operation string, id, version int64, row *Parameter) error {
	if err := lockPolicyShared(tx); err != nil {
		return err
	}
	if err := auth.Authorize(tx, account, operation); err != nil {
		return err
	}
	return lockParameterRow(tx, account, id, version, row)
}

func lockParameterRow(tx *gorm.DB, account auth.Account, id, version int64, row *Parameter) error {
	// The compatibility view is a UNION. Lock its owning document or custom row before checking versions.
	result := tx.Exec(`SELECT id FROM sys_config WHERE EXISTS
          (SELECT FROM jsonb_each(parameter_meta) m WHERE (m.value->>'id')::bigint=?) FOR UPDATE`, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		err := tx.Table("sys_parameter").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=?", id).Take(row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrParameterNotFound
		}
		if err != nil {
			return err
		}
	} else if err := findParameter(tx.Where("id=?", id), row); err != nil {
		return err
	}
	if adminOnlyParameter(row.Key) {
		if err := protectAdministrator(tx, account.ID, account.ID, false); err != nil {
			return err
		}
	}
	if row.Version != version {
		return ErrParameterVersion
	}
	return nil
}

func findParameter(query *gorm.DB, row *Parameter) error {
	err := query.Table("parameter_catalog").Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrParameterNotFound
	}
	return err
}
