package auth

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"gorm.io/gorm"
	"zelior/internal/requestlog"
)

type Menu struct {
	ID             int64   `json:"id,string"`
	ParentID       *int64  `json:"parent_id,string"`
	Kind           string  `json:"kind"`
	Title          string  `json:"title"`
	Icon           *string `json:"icon"`
	IconColor      *string `json:"icon_color"`
	RoutePath      *string `json:"route_path"`
	OpenMode       string  `json:"open_mode"`
	TargetURL      *string `json:"target_url"`
	PermissionCode *string `json:"permission_code"`
}

type MenuAccess struct {
	Menus        []Menu   `json:"menus"`
	Permissions  []string `json:"permissions"`
	IsSuperAdmin bool     `json:"is_super_admin"`
}

func (s *Service) Menus(ctx context.Context, account Account) (MenuAccess, error) {
	defer requestlog.Record(ctx, requestlog.Authorization, time.Now())
	access := MenuAccess{Menus: []Menu{}, Permissions: []string{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := checkAccount(tx, account); err != nil {
			return err
		}
		if err := tx.Raw(`SELECT EXISTS (
			SELECT 1 FROM sys_user_role ur JOIN sys_role r ON r.id = ur.role_id
			WHERE ur.user_id = ? AND r.status = 'ENABLED' AND r.code = 'SUPER_ADMIN'
		)`, account.ID).Row().Scan(&access.IsSuperAdmin); err != nil {
			return err
		}
		var rows []struct {
			Menu
			Granted bool
		}
		if err := tx.Raw(EnabledMenusCTE+`,
			granted(id) AS (
				SELECT e.id FROM enabled_menu e WHERE ? OR EXISTS (
					SELECT 1 FROM sys_role_menu rm JOIN sys_role r ON r.id = rm.role_id
					JOIN sys_user_role ur ON ur.role_id = r.id
					WHERE rm.menu_id = e.id AND ur.user_id = ? AND r.status = 'ENABLED'
				)
			),
			visible(id, parent_id) AS (
				SELECT m.id, m.parent_id FROM sys_menu m JOIN granted g ON g.id = m.id WHERE m.kind <> 'BUTTON'
				UNION
				SELECT p.id, p.parent_id FROM sys_menu p JOIN visible v ON v.parent_id = p.id
			)
			SELECT m.id, m.parent_id, m.kind, m.title, m.icon, m.icon_color, m.route_path, m.open_mode, m.target_url, m.permission_code,
				g.id IS NOT NULL AS granted
			FROM sys_menu m LEFT JOIN visible v ON v.id = m.id LEFT JOIN granted g ON g.id = m.id
			WHERE v.id IS NOT NULL OR g.id IS NOT NULL
			ORDER BY m.sort_order, m.id`, access.IsSuperAdmin, account.ID).Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if row.Kind != "BUTTON" {
				access.Menus = append(access.Menus, row.Menu)
			}
			if row.Granted && row.PermissionCode != nil {
				access.Permissions = append(access.Permissions, *row.PermissionCode)
			}
		}
		slices.Sort(access.Permissions)
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return access, err
}
