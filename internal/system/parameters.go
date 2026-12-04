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
	"zelior/internal/cache"
	"zelior/internal/rediskey"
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
	DB     *gorm.DB
	Cache  *cache.Cache
	Prefix string
}

type Parameter struct {
	ID          int64     `json:"id,string"`
	Key         string    `json:"key"`
	ValueType   string    `json:"value_type"`
	Value       string    `json:"value"`
	Sensitive   bool      `json:"sensitive,omitempty" gorm:"-"`
	Configured  bool      `json:"configured,omitempty" gorm:"-"`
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
	err := findParameter(tx.Select("value", "value_type").Where("key = ?", key), &row)
	return parameterValue{Value: row.Value, Type: row.ValueType}, err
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
		query := tx.Table("sys_parameter")
		if filters.Keyword != "" {
			pattern := literalContains(filters.Keyword)
			query = query.Where("(key ILIKE ? ESCAPE '!' OR description ILIKE ? ESCAPE '!')", pattern, pattern)
		}
		if filters.ValueType != "" {
			query = query.Where("value_type = ?", filters.ValueType)
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		return query.Order("id").Offset((filters.Page - 1) * filters.Size).Limit(filters.Size).Find(&rows).Error
	})
	for i := range rows {
		redactParameter(&rows[i])
	}
	return rows, total, err
}

func (p Parameters) Get(ctx context.Context, account auth.Account, id int64) (Parameter, error) {
	var row Parameter
	err := readAuthorized(p.DB, ctx, account, ParameterRead, func(tx *gorm.DB) error {
		return findParameter(tx.Where("id = ?", id), &row)
	})
	redactParameter(&row)
	return row, err
}

// Value reads the current business configuration for an internal caller.
func (p Parameters) Value(ctx context.Context, key string) (value, valueType string, err error) {
	if key == InitialPasswordKey {
		return "", "", ErrParameterFields
	}
	if len(key) > 100 || !parameterKeyPattern.MatchString(key) {
		return "", "", ErrParameterFields
	}
	result, err := cache.Read(ctx, p.Cache, rediskey.CacheParameter(p.Prefix, key), cacheableParameterValue, func(ctx context.Context) (parameterValue, error) {
		return readParameterValue(p.DB.WithContext(ctx), key)
	})
	return result.Value, result.Type, err
}

func (p Parameters) Warm(ctx context.Context) error {
	return cache.Warm(ctx, func(ctx context.Context, cursor int64) ([]cache.WarmKey, error) {
		var keys []cache.WarmKey
		err := p.DB.WithContext(ctx).Table("sys_parameter").Select("id, key").
			Where("id > ? AND key <> ?", cursor, InitialPasswordKey).Order("id").Limit(100).Find(&keys).Error
		return keys, err
	}, func(ctx context.Context, key string) error {
		return p.loadCache(ctx, key)
	})
}

func (p Parameters) loadCache(ctx context.Context, key string) error {
	if len(key) > 100 || !parameterKeyPattern.MatchString(key) {
		return ErrParameterFields
	}
	err := cache.WarmRead(ctx, p.Cache, rediskey.CacheParameter(p.Prefix, key), cacheableParameterValue, func(ctx context.Context) (parameterValue, error) {
		return readParameterValue(p.DB.WithContext(ctx), key)
	})
	if errors.Is(err, ErrParameterNotFound) {
		return nil
	}
	return err
}

func cacheableParameterValue(data parameterValue) bool {
	return validParameterValue(data.Type, data.Value)
}

func (p Parameters) publishCache(ctx context.Context, tx *gorm.DB, key string) error {
	return p.Cache.Sync(ctx, rediskey.CacheParameter(p.Prefix, key), func() (any, error) {
		if key == InitialPasswordKey {
			return nil, nil
		}
		value, err := readParameterValue(tx, key)
		if errors.Is(err, ErrParameterNotFound) {
			return nil, nil
		}
		if err == nil && !validParameterValue(value.Type, value.Value) {
			return nil, nil
		}
		return value, err
	})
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
		if input.Key == InitialPasswordKey {
			return ErrParameterKey
		}
		if len(input.Key) > 100 || !parameterKeyPattern.MatchString(input.Key) || !IsParameterType(input.ValueType) ||
			!validParameterText(input.Description, 300) {
			return ErrParameterFields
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
		if err := enqueueCache(tx, cacheParameter, row.Key); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, ParameterCreate, "PARAMETER", row.ID, start)
	})
	if err == nil {
		syncCacheChange(ctx, p.DB, cacheParameter, row.Key, p.publishCache)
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
		if row.Key == InitialPasswordKey {
			if err := protectAdministrator(tx, account.ID, account.ID, false); err != nil {
				return err
			}
			if patch.Value != nil {
				if !validInitialPassword(*patch.Value) {
					return ErrInitialPasswordValue
				}
				changes["value"] = auth.HashPassword(*patch.Value)
				changes["value_type"] = "STRING"
			}
		} else if patch.Value != nil && *patch.Value != row.Value {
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
		if err := tx.Table("sys_parameter").Where("id = ?", id).Updates(changes).Error; err != nil {
			return err
		}
		if err := findParameter(tx.Where("id = ?", id), &row); err != nil {
			return err
		}
		if valueChanged {
			if err := enqueueCache(tx, cacheParameter, row.Key); err != nil {
				return err
			}
		}
		return auditWrite(tx, requestID, account.ID, ParameterUpdate, "PARAMETER", id, start)
	})
	if err == nil && valueChanged {
		syncCacheChange(ctx, p.DB, cacheParameter, row.Key, p.publishCache)
	}
	redactParameter(&row)
	return row, err
}

func (p Parameters) Delete(ctx context.Context, account auth.Account, requestID string, id, version int64) error {
	start := time.Now()
	var row Parameter
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockParameter(tx, account, ParameterDelete, id, version, &row); err != nil {
			return err
		}
		if row.Required || row.Key == InitialPasswordKey {
			return ErrParameterRequired
		}
		if err := tx.Exec("DELETE FROM sys_parameter WHERE id = ?", id).Error; err != nil {
			return err
		}
		if err := enqueueCache(tx, cacheParameter, row.Key); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, ParameterDelete, "PARAMETER", id, start)
	})
	if err == nil {
		syncCacheChange(ctx, p.DB, cacheParameter, row.Key, p.publishCache)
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
	if err := findParameter(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id), row); err != nil {
		return err
	}
	if row.Version != version {
		return ErrParameterVersion
	}
	return nil
}

func findParameter(query *gorm.DB, row *Parameter) error {
	err := query.Table("sys_parameter").Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrParameterNotFound
	}
	return err
}
