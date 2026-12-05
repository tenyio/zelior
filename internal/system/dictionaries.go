package system

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
	"zelior/internal/cache"
	"zelior/internal/rediskey"
)

const (
	DictionaryList   = "system:dict:list"
	DictionaryRead   = "system:dict:read"
	DictionaryCreate = "system:dict:create"
	DictionaryUpdate = "system:dict:update"
	DictionaryDelete = "system:dict:delete"
)

var (
	ErrDictionaryNotFound = errors.New("dictionary or item not found")
	ErrDictionaryConflict = errors.New("dictionary code or item value already exists")
	ErrDictionaryVersion  = errors.New("dictionary version conflict")
	ErrDictionaryInUse    = errors.New("dictionary contains items")
)

type Dictionaries struct {
	DB     *gorm.DB
	Cache  *cache.Cache
	Prefix string
}

type DictionaryType struct {
	ID        int64     `json:"id,string"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DictionaryItem struct {
	ID        int64     `json:"id,string"`
	TypeID    int64     `json:"type_id,string"`
	Value     string    `json:"value"`
	Label     string    `json:"label"`
	SortOrder int       `json:"sort_order"`
	Status    string    `json:"status"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DictionaryOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func ValidDictionaryCode(code string) bool {
	return len(code) <= 100 && parameterKeyPattern.MatchString(code)
}

func (d Dictionaries) Options(ctx context.Context, code string) ([]DictionaryOption, error) {
	if !ValidDictionaryCode(code) {
		return nil, ErrDictionaryNotFound
	}
	return cache.Read(ctx, d.Cache, rediskey.CacheDictionary(d.Prefix, code), validDictionaryOptions, func(ctx context.Context) ([]DictionaryOption, error) {
		return d.readOptions(ctx, code)
	})
}

func (d Dictionaries) readOptions(ctx context.Context, code string) ([]DictionaryOption, error) {
	var options []DictionaryOption
	err := d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		options, err = readDictionaryOptions(tx, code)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return options, err
}

func readDictionaryOptions(tx *gorm.DB, code string) ([]DictionaryOption, error) {
	var kind DictionaryType
	if err := dictionaryRow(tx.Table("sys_dict_type").Where("code = ? AND status = 'ENABLED'", code), &kind); err != nil {
		return nil, err
	}
	options := make([]DictionaryOption, 0)
	err := tx.Table("sys_dict_item").Select("value, label").Where("type_id = ? AND status = 'ENABLED'", kind.ID).
		Order("sort_order, id").Find(&options).Error
	return options, err
}

func validDictionaryOptions(options []DictionaryOption) bool {
	if options == nil {
		return false
	}
	for _, option := range options {
		if option.Value == "" || option.Label == "" || !validParameterText(option.Value, 100) || !validParameterText(option.Label, 100) {
			return false
		}
	}
	return true
}

func (d Dictionaries) Warm(ctx context.Context) error {
	return cache.Warm(ctx, func(ctx context.Context, cursor int64) ([]cache.WarmKey, error) {
		var keys []cache.WarmKey
		err := d.DB.WithContext(ctx).Table("sys_dict_type").Select("id, code AS key").
			Where("id > ? AND status = 'ENABLED'", cursor).Order("id").Limit(100).Find(&keys).Error
		return keys, err
	}, func(ctx context.Context, code string) error {
		return d.loadCache(ctx, code)
	})
}

func (d Dictionaries) loadCache(ctx context.Context, code string) error {
	if !ValidDictionaryCode(code) {
		return nil
	}
	err := cache.WarmRead(ctx, d.Cache, rediskey.CacheDictionary(d.Prefix, code), validDictionaryOptions, func(ctx context.Context) ([]DictionaryOption, error) {
		return d.readOptions(ctx, code)
	})
	if errors.Is(err, ErrDictionaryNotFound) {
		return nil
	}
	return err
}

func (d Dictionaries) publishCache(ctx context.Context, tx *gorm.DB, code string) error {
	return d.Cache.Sync(ctx, rediskey.CacheDictionary(d.Prefix, code), func() (any, error) {
		options, err := readDictionaryOptions(tx, code)
		if errors.Is(err, ErrDictionaryNotFound) || (err == nil && !validDictionaryOptions(options)) {
			return nil, nil
		}
		return options, err
	})
}

type DictionaryQuery struct {
	Page, Size int
	Keyword    string
	Status     string
	Hierarchy  bool
}

func (d Dictionaries) Types(ctx context.Context, actor auth.Account, filters DictionaryQuery) ([]DictionaryType, int64, error) {
	rows := make([]DictionaryType, 0)
	var total int64
	err := readAuthorized(d.DB, ctx, actor, DictionaryList, func(tx *gorm.DB) error {
		return dictionaryPage(tx.Table("sys_dict_type"), filters, "code", "name", "id", &rows, &total)
	})
	return rows, total, err
}

type DictionaryItems struct {
	Dictionary DictionaryType
	Rows       []DictionaryItem
	Total      int64
}

func (d Dictionaries) Items(ctx context.Context, actor auth.Account, parentID int64, filters DictionaryQuery) (DictionaryItems, error) {
	page := DictionaryItems{Rows: make([]DictionaryItem, 0)}
	err := readAuthorized(d.DB, ctx, actor, DictionaryList, func(tx *gorm.DB) error {
		if err := dictionaryRow(tx.Table("sys_dict_type").Where("id = ?", parentID), &page.Dictionary); err != nil {
			return err
		}
		items := tx.Table("sys_dict_item").Where("type_id = ?", parentID)
		if filters.Hierarchy {
			err := items.Order("sort_order, id").Find(&page.Rows).Error
			page.Total = int64(len(page.Rows))
			return err
		}
		return dictionaryPage(items, filters, "value", "label", "sort_order, id", &page.Rows, &page.Total)
	})
	return page, err
}

// The column and order strings are defined by the two management lists.
func dictionaryPage(query *gorm.DB, filters DictionaryQuery, key, text, order string, rows any, total *int64) error {
	if filters.Keyword != "" {
		pattern := literalContains(filters.Keyword)
		query = query.Where("("+key+" ILIKE ? ESCAPE '!' OR "+text+" ILIKE ? ESCAPE '!')", pattern, pattern)
	}
	if filters.Status != "" {
		query = query.Where("status = ?", filters.Status)
	}
	if err := query.Session(&gorm.Session{}).Count(total).Error; err != nil {
		return err
	}
	return query.Order(order).Offset((filters.Page - 1) * filters.Size).Limit(filters.Size).Find(rows).Error
}

func (d Dictionaries) Type(ctx context.Context, actor auth.Account, id int64) (DictionaryType, error) {
	var row DictionaryType
	err := readAuthorized(d.DB, ctx, actor, DictionaryRead, func(tx *gorm.DB) error {
		return dictionaryRow(tx.Table("sys_dict_type").Where("id = ?", id), &row)
	})
	return row, err
}

func (d Dictionaries) Item(ctx context.Context, actor auth.Account, parentID, id int64) (DictionaryItem, error) {
	var row DictionaryItem
	err := readAuthorized(d.DB, ctx, actor, DictionaryRead, func(tx *gorm.DB) error {
		return dictionaryRow(tx.Table("sys_dict_item").Where("type_id = ? AND id = ?", parentID, id), &row)
	})
	return row, err
}

func (d Dictionaries) CreateType(ctx context.Context, actor auth.Account, requestID string, input DictionaryType) (DictionaryType, error) {
	var row DictionaryType
	err := d.write(ctx, actor, requestID, DictionaryCreate, "DICT_TYPE", func(tx *gorm.DB) (int64, string, error) {
		insert := tx.Raw(`INSERT INTO sys_dict_type (code, name, status)
			VALUES (?, ?, ?) ON CONFLICT (code) DO NOTHING RETURNING *`, input.Code, input.Name, input.Status).Scan(&row)
		return row.ID, row.Code, dictionaryInsertError(insert)
	})
	return row, err
}

func (d Dictionaries) CreateItem(ctx context.Context, actor auth.Account, requestID string, input DictionaryItem) (DictionaryItem, error) {
	var row DictionaryItem
	err := d.write(ctx, actor, requestID, DictionaryCreate, "DICT_ITEM", func(tx *gorm.DB) (int64, string, error) {
		parent, err := lockDictionaryType(tx, input.TypeID)
		if err != nil {
			return 0, "", err
		}
		insert := tx.Raw(`INSERT INTO sys_dict_item (type_id, value, label, sort_order, status)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (type_id, value) DO NOTHING RETURNING *`,
			input.TypeID, input.Value, input.Label, input.SortOrder, input.Status).Scan(&row)
		return row.ID, parent.Code, dictionaryInsertError(insert)
	})
	return row, err
}

type DictionaryPatch struct {
	Name      *string
	Label     *string
	SortOrder *int
	Status    *string
	Version   int64
}

func (d Dictionaries) UpdateType(ctx context.Context, actor auth.Account, requestID string, id int64, patch DictionaryPatch) (DictionaryType, error) {
	var row DictionaryType
	err := d.write(ctx, actor, requestID, DictionaryUpdate, "DICT_TYPE", func(tx *gorm.DB) (int64, string, error) {
		locked, err := lockDictionaryType(tx, id)
		if err != nil {
			return id, "", err
		}
		if locked.Version != patch.Version {
			return id, "", ErrDictionaryVersion
		}
		row = locked
		changes := map[string]any{}
		if patch.Name != nil && *patch.Name != row.Name {
			changes["name"] = *patch.Name
		}
		if patch.Status != nil && *patch.Status != row.Status {
			changes["status"] = *patch.Status
		}
		if len(changes) == 0 {
			return id, "", nil
		}
		return id, row.Code, updateDictionaryRow(tx.Table("sys_dict_type").Where("id = ?", id), changes, &row)
	})
	return row, err
}

func (d Dictionaries) UpdateItem(ctx context.Context, actor auth.Account, requestID string, parentID, id int64, patch DictionaryPatch) (DictionaryItem, error) {
	var row DictionaryItem
	err := d.write(ctx, actor, requestID, DictionaryUpdate, "DICT_ITEM", func(tx *gorm.DB) (int64, string, error) {
		parent, err := lockDictionaryType(tx, parentID)
		if err != nil {
			return id, "", err
		}
		query := tx.Table("sys_dict_item").Where("type_id = ? AND id = ?", parentID, id)
		if err := dictionaryRow(query, &row); err != nil {
			return id, "", err
		}
		if row.Version != patch.Version {
			return id, "", ErrDictionaryVersion
		}
		changes := map[string]any{}
		if patch.Label != nil && *patch.Label != row.Label {
			changes["label"] = *patch.Label
		}
		if patch.SortOrder != nil && *patch.SortOrder != row.SortOrder {
			changes["sort_order"] = *patch.SortOrder
		}
		if patch.Status != nil && *patch.Status != row.Status {
			changes["status"] = *patch.Status
		}
		if len(changes) == 0 {
			return id, "", nil
		}
		return id, parent.Code, updateDictionaryRow(query, changes, &row)
	})
	return row, err
}

func (d Dictionaries) DeleteType(ctx context.Context, actor auth.Account, requestID string, id, version int64) error {
	return d.write(ctx, actor, requestID, DictionaryDelete, "DICT_TYPE", func(tx *gorm.DB) (int64, string, error) {
		row, err := lockDictionaryType(tx, id)
		if err != nil {
			return id, "", err
		}
		if row.Version != version {
			return id, "", ErrDictionaryVersion
		}
		var hasItems bool
		if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM sys_dict_item WHERE type_id = ?)", id).Scan(&hasItems).Error; err != nil {
			return id, "", err
		}
		if hasItems {
			return id, "", ErrDictionaryInUse
		}
		return id, row.Code, tx.Exec("DELETE FROM sys_dict_type WHERE id = ?", id).Error
	})
}

func (d Dictionaries) DeleteItem(ctx context.Context, actor auth.Account, requestID string, parentID, id, version int64) error {
	return d.write(ctx, actor, requestID, DictionaryDelete, "DICT_ITEM", func(tx *gorm.DB) (int64, string, error) {
		parent, err := lockDictionaryType(tx, parentID)
		if err != nil {
			return id, "", err
		}
		var row DictionaryItem
		if err := dictionaryRow(tx.Table("sys_dict_item").Where("type_id = ? AND id = ?", parentID, id), &row); err != nil {
			return id, "", err
		}
		if row.Version != version {
			return id, "", ErrDictionaryVersion
		}
		return id, parent.Code, tx.Exec("DELETE FROM sys_dict_item WHERE type_id = ? AND id = ?", parentID, id).Error
	})
}

func (d Dictionaries) DeleteItems(ctx context.Context, actor auth.Account, requestID string, parentID int64, versions map[int64]int64) error {
	return d.write(ctx, actor, requestID, DictionaryDelete, "DICT_TYPE", func(tx *gorm.DB) (int64, string, error) {
		parent, err := lockDictionaryType(tx, parentID)
		if err != nil {
			return parentID, "", err
		}
		ids := make([]int64, 0, len(versions))
		for id := range versions {
			ids = append(ids, id)
		}
		var rows []DictionaryItem
		if err := tx.Table("sys_dict_item").Select("id", "version").Where("type_id = ? AND id IN ?", parentID, ids).Find(&rows).Error; err != nil {
			return parentID, "", err
		}
		if len(rows) != len(ids) {
			return parentID, "", ErrDictionaryNotFound
		}
		for _, row := range rows {
			if row.Version != versions[row.ID] {
				return parentID, "", ErrDictionaryVersion
			}
		}
		return parentID, parent.Code, tx.Exec("DELETE FROM sys_dict_item WHERE type_id = ? AND id IN ?", parentID, ids).Error
	})
}

func (d Dictionaries) write(ctx context.Context, actor auth.Account, requestID, operation, target string, run func(*gorm.DB) (int64, string, error)) error {
	start := time.Now()
	var code string
	err := d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, actor, operation); err != nil {
			return err
		}
		id, changedCode, err := run(tx)
		if err != nil || changedCode == "" {
			return err
		}
		code = changedCode
		if err := enqueueCache(tx, cacheDict, code); err != nil {
			return err
		}
		return auditWrite(tx, requestID, actor.ID, operation, target, id, start)
	})
	if err == nil && code != "" {
		syncCacheChange(ctx, d.DB, cacheDict, code, d.publishCache)
	}
	return err
}

func lockDictionaryType(tx *gorm.DB, id int64) (DictionaryType, error) {
	var row DictionaryType
	err := dictionaryRow(tx.Table("sys_dict_type").Where("id = ?", id).Clauses(clause.Locking{Strength: "UPDATE"}), &row)
	return row, err
}

func dictionaryRow(query *gorm.DB, row any) error {
	err := query.Session(&gorm.Session{}).Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrDictionaryNotFound
	}
	return err
}

func dictionaryInsertError(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrDictionaryConflict
	}
	return nil
}

func updateDictionaryRow(query *gorm.DB, changes map[string]any, row any) error {
	changes["version"] = gorm.Expr("version + 1")
	changes["updated_at"] = gorm.Expr("now()")
	return query.Session(&gorm.Session{}).Clauses(clause.Returning{}).Model(row).Updates(changes).Error
}
