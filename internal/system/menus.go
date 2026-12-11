package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/monitor"
)

const (
	MenuList   = "system:menu:list"
	MenuRead   = "system:menu:read"
	MenuCreate = "system:menu:create"
	MenuUpdate = "system:menu:update"
	MenuDelete = "system:menu:delete"
)

var (
	ErrMenuVersion     = errors.New("menu version conflict")
	ErrMenuCode        = errors.New("menu permission code already exists")
	ErrMenuParent      = errors.New("invalid menu parent")
	ErrBuiltInMenu     = errors.New("built-in menu is protected")
	ErrMenuDestination = errors.New("menu destination can only be changed on a custom page")
	ErrMenuIcon        = errors.New("menu icon is only supported for catalogs and pages")
	ErrMenuIconColor   = errors.New("menu icon color requires an icon")
)

type Menus struct{ DB *gorm.DB }

type Menu struct {
	auth.Menu
	SortOrder int    `json:"sort_order"`
	Status    string `json:"status"`
	Version   int64  `json:"version"`
	BuiltIn   bool   `json:"built_in" gorm:"-"`
}

type MenuPatch struct {
	Version         int64
	Move            bool
	ParentID        *int64
	Title           *string
	ChangeIcon      bool
	Icon            *string
	ChangeIconColor bool
	IconColor       *string
	SortOrder       *int
	Status          *string
	Destination     *MenuDestination
}

type MenuDestination struct {
	OpenMode  string
	RoutePath *string
	TargetURL *string
}

func (m Menus) List(ctx context.Context, account auth.Account) ([]Menu, error) {
	rows := make([]Menu, 0)
	err := readAuthorized(m.DB, ctx, account, MenuList, func(tx *gorm.DB) error {
		return tx.Table("sys_menu").Order("sort_order, id").Find(&rows).Error
	})
	for i := range rows {
		rows[i].BuiltIn = builtInMenu(rows[i].PermissionCode)
	}
	return rows, err
}

func (m Menus) Get(ctx context.Context, account auth.Account, id int64) (Menu, error) {
	var row Menu
	err := readAuthorized(m.DB, ctx, account, MenuRead, func(tx *gorm.DB) error {
		return findMenu(tx, id, &row)
	})
	return row, err
}

func (m Menus) Create(ctx context.Context, account auth.Account, requestID string, input Menu) (Menu, error) {
	var row Menu
	start := time.Now()
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := authorizeMenuWrite(tx, account, MenuCreate); err != nil {
			return err
		}
		if err := validateMenuParent(tx, 0, input.Kind, input.ParentID); err != nil {
			return err
		}
		result := tx.Raw(`INSERT INTO sys_menu (parent_id, kind, title, icon, icon_color, route_path, open_mode, target_url, permission_code, sort_order, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (permission_code) DO NOTHING RETURNING *`,
			input.ParentID, input.Kind, input.Title, input.Icon, input.IconColor, input.RoutePath, input.OpenMode, input.TargetURL, input.PermissionCode, input.SortOrder, input.Status).Scan(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrMenuCode
		}
		row.BuiltIn = builtInMenu(row.PermissionCode)
		return auditWrite(tx, requestID, account.ID, MenuCreate, "MENU", row.ID, start)
	})
	return row, err
}

func (m Menus) Update(ctx context.Context, account auth.Account, requestID string, id int64, patch MenuPatch) (Menu, error) {
	var row Menu
	start := time.Now()
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockMenuForWrite(tx, account, MenuUpdate, id, patch.Version, &row); err != nil {
			return err
		}
		changes := map[string]any{}
		if patch.Move && menuParentID(row.ParentID) != menuParentID(patch.ParentID) {
			if err := validateMenuParent(tx, id, row.Kind, patch.ParentID); err != nil {
				return err
			}
			changes["parent_id"] = patch.ParentID
		}
		if patch.Title != nil && *patch.Title != row.Title {
			changes["title"] = *patch.Title
		}
		if patch.ChangeIcon || patch.ChangeIconColor {
			icon, color := row.Icon, row.IconColor
			if patch.ChangeIcon {
				icon = patch.Icon
				if icon == nil {
					color = nil
				}
			}
			if patch.ChangeIconColor {
				color = patch.IconColor
			}
			if row.Kind == "BUTTON" && (icon != nil || color != nil) {
				return ErrMenuIcon
			}
			if icon == nil && color != nil {
				return ErrMenuIconColor
			}
			if !equalMenuField(row.Icon, icon) {
				changes["icon"] = icon
			}
			if !equalMenuField(row.IconColor, color) {
				changes["icon_color"] = color
			}
		}
		if patch.SortOrder != nil && *patch.SortOrder != row.SortOrder {
			changes["sort_order"] = *patch.SortOrder
		}
		if patch.Status != nil && *patch.Status != row.Status {
			changes["status"] = *patch.Status
		}
		if destination := patch.Destination; destination != nil {
			if row.Kind != "PAGE" || row.BuiltIn {
				return ErrMenuDestination
			}
			if destination.OpenMode != row.OpenMode {
				changes["open_mode"] = destination.OpenMode
			}
			if !equalMenuField(row.RoutePath, destination.RoutePath) {
				changes["route_path"] = destination.RoutePath
			}
			if !equalMenuField(row.TargetURL, destination.TargetURL) {
				changes["target_url"] = destination.TargetURL
			}
		}
		if len(changes) == 0 {
			return nil
		}
		changes["version"] = gorm.Expr("version + 1")
		changes["updated_at"] = gorm.Expr("now()")
		if err := tx.Table("sys_menu").Where("id = ?", id).Updates(changes).Error; err != nil {
			return err
		}
		if err := findMenu(tx, id, &row); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, MenuUpdate, "MENU", id, start)
	})
	return row, err
}

func equalMenuField(left, right *string) bool {
	return left == right || (left != nil && right != nil && *left == *right)
}

func (m Menus) Delete(ctx context.Context, account auth.Account, requestID string, id, version int64) error {
	start := time.Now()
	return m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row Menu
		if err := lockMenuForWrite(tx, account, MenuDelete, id, version, &row); err != nil {
			return err
		}
		if row.BuiltIn {
			return ErrBuiltInMenu
		}
		const subtree = `WITH RECURSIVE subtree(id) AS (
			SELECT id FROM sys_menu WHERE id = ?
			UNION
			SELECT child.id FROM sys_menu child JOIN subtree parent ON child.parent_id = parent.id
		)`
		var codes []string
		if err := tx.Raw(subtree+` SELECT permission_code FROM sys_menu
			WHERE id IN (SELECT id FROM subtree) AND permission_code IS NOT NULL`, id).Scan(&codes).Error; err != nil {
			return err
		}
		for _, code := range codes {
			if builtInMenu(&code) {
				return ErrBuiltInMenu
			}
		}
		if err := tx.Exec(subtree+`, deleted_grants AS (
			DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM subtree) RETURNING role_id
		)
		UPDATE sys_role SET version = version + 1, updated_at = now()
		WHERE id IN (SELECT role_id FROM deleted_grants)`, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(subtree+` DELETE FROM sys_menu WHERE id IN (SELECT id FROM subtree)`, id).Error; err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, MenuDelete, "MENU", id, start)
	})
}

func authorizeMenuWrite(tx *gorm.DB, account auth.Account, operation string) error {
	if err := lockPolicy(tx); err != nil {
		return err
	}
	if err := auth.Authorize(tx, account, operation); err != nil {
		return err
	}
	// Editing the menu hierarchy can activate existing grants for other accounts.
	return protectAdministrator(tx, account.ID, account.ID, false)
}

func lockMenuForWrite(tx *gorm.DB, account auth.Account, operation string, id, version int64, row *Menu) error {
	if err := authorizeMenuWrite(tx, account, operation); err != nil {
		return err
	}
	if err := findMenu(tx, id, row); err != nil {
		return err
	}
	if row.Version != version {
		return ErrMenuVersion
	}
	return nil
}

func findMenu(tx *gorm.DB, id int64, row *Menu) error {
	err := tx.Table("sys_menu").Where("id = ?", id).Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrMenuNotFound
	}
	row.BuiltIn = builtInMenu(row.PermissionCode)
	return err
}

func validateMenuParent(tx *gorm.DB, id int64, kind string, parentID *int64) error {
	if parentID == nil {
		if kind == "BUTTON" {
			return ErrMenuParent
		}
		return nil
	}
	var parent Menu
	if err := findMenu(tx, *parentID, &parent); err != nil {
		if errors.Is(err, ErrMenuNotFound) {
			return ErrMenuParent
		}
		return err
	}
	if kind == "BUTTON" && parent.Kind != "PAGE" || kind != "BUTTON" && parent.Kind != "CATALOG" {
		return ErrMenuParent
	}
	var cycle bool
	err := tx.Raw(`WITH RECURSIVE ancestor(id, parent_id) AS (
		SELECT id, parent_id FROM sys_menu WHERE id = ?
		UNION
		SELECT m.id, m.parent_id FROM sys_menu m JOIN ancestor a ON m.id = a.parent_id
	) SELECT EXISTS (SELECT 1 FROM ancestor WHERE id = ?)`, *parentID, id).Row().Scan(&cycle)
	if err != nil {
		return err
	}
	if cycle {
		return ErrMenuParent
	}
	return nil
}

func menuParentID(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func builtInMenu(code *string) bool {
	if code == nil {
		return false
	}
	switch *code {
	case UserList, UserRead, UserCreate, UserUpdate, UserDelete, UserGrant, UserResetPassword,
		RoleList, RoleRead, RoleCreate, RoleUpdate, RoleDelete, RoleGrant,
		ParameterList, ParameterRead, ParameterCreate, ParameterUpdate, ParameterDelete,
		DictionaryList, DictionaryRead, DictionaryCreate, DictionaryUpdate, DictionaryDelete,
		MenuList, MenuRead, MenuCreate, MenuUpdate, MenuDelete, OperationLogList, OperationLogRead, LoginLogList, LoginLogRead,
		JobList, JobUpdate, JobExecute, JobRunList, monitor.Read, "open:application:manage", "open:dict:read":
		return true
	}
	return false
}
