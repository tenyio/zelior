package auth

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"gorm.io/gorm"
	"zelior/internal/requestlog"
)

// The registry is the allowlist for both the console and Casbin. Page grants
// control admission, while action grants remain independently assignable.
type Permission struct {
	Code           string `json:"code"`
	Module         string `json:"module"`
	Title          string `json:"title"`
	Page           bool   `json:"page"`
	SuperAdminOnly bool   `json:"super_admin_only,omitempty"`
}

var registry = []Permission{
	{Code: "content:attachment:list", Module: "附件库", Title: "查看附件库", Page: true},
	{Code: "content:attachment:upload", Module: "附件库", Title: "上传附件"},
	{Code: "content:attachment:update", Module: "附件库", Title: "重命名及移动附件"},
	{Code: "content:attachment:detach", Module: "附件库", Title: "取消 S3 关联"},
	{Code: "content:s3:list", Module: "S3 关联", Title: "查看 S3 关联", Page: true},
	{Code: "content:s3:associate", Module: "S3 关联", Title: "关联 S3 附件"},
	{Code: "content:attachment:delete", Module: "附件库", Title: "删除附件"},
	{Code: "content:attachment:group", Module: "附件库", Title: "管理附件分组"},
	{Code: "content:attachment:policy", Module: "附件库", Title: "管理存储策略"},
	{Code: "content:menu:list", Module: "站点菜单", Title: "查看菜单", Page: true},
	{Code: "content:menu:create", Module: "站点菜单", Title: "新建及克隆菜单"},
	{Code: "content:menu:update", Module: "站点菜单", Title: "编辑菜单及菜单项"},
	{Code: "content:menu:primary", Module: "站点菜单", Title: "设置主菜单"},
	{Code: "content:menu:delete", Module: "站点菜单", Title: "删除菜单"},

	{Code: "system:user:list", Module: "用户管理", Title: "查看用户列表", Page: true},
	{Code: "system:user:read", Module: "用户管理", Title: "查看用户详情"},
	{Code: "system:user:create", Module: "用户管理", Title: "新增用户"},
	{Code: "system:user:update", Module: "用户管理", Title: "编辑用户"},
	{Code: "system:user:delete", Module: "用户管理", Title: "删除用户"},
	{Code: "system:user:grant", Module: "用户管理", Title: "分配用户角色"},
	{Code: "system:user:reset-password", Module: "用户管理", Title: "重置用户密码"},
	{Code: "system:role:list", Module: "角色管理", Title: "查看角色列表", Page: true},
	{Code: "system:role:read", Module: "角色管理", Title: "查看角色详情"},
	{Code: "system:role:create", Module: "角色管理", Title: "新增角色"},
	{Code: "system:role:update", Module: "角色管理", Title: "编辑角色"},
	{Code: "system:role:delete", Module: "角色管理", Title: "删除角色"},
	{Code: "system:role:grant", Module: "角色管理", Title: "分配角色权限"},
	{Code: "system:parameter:list", Module: "参数管理", Title: "查看参数列表", Page: true},
	{Code: "system:parameter:read", Module: "参数管理", Title: "查看参数详情"},
	{Code: "system:parameter:create", Module: "参数管理", Title: "新增参数"},
	{Code: "system:parameter:update", Module: "参数管理", Title: "编辑参数"},
	{Code: "system:parameter:delete", Module: "参数管理", Title: "删除参数"},
	{Code: "system:dict:list", Module: "字典管理", Title: "查看字典列表", Page: true},
	{Code: "system:dict:read", Module: "字典管理", Title: "查看字典详情"},
	{Code: "system:dict:create", Module: "字典管理", Title: "新增字典及明细"},
	{Code: "system:dict:update", Module: "字典管理", Title: "编辑字典及明细"},
	{Code: "system:dict:delete", Module: "字典管理", Title: "删除字典及明细"},
	{Code: "system:operation-log:list", Module: "操作日志", Title: "查看操作日志列表", Page: true},
	{Code: "system:operation-log:read", Module: "操作日志", Title: "查看操作日志详情"},
	{Code: "system:login-log:list", Module: "登录日志", Title: "查看登录日志列表", Page: true},
	{Code: "system:login-log:read", Module: "登录日志", Title: "查看登录日志详情"},
	{Code: "system:monitor:read", Module: "服务监控", Title: "查看服务监控", Page: true},
	{Code: "system:job:list", Module: "定时任务", Title: "查看任务列表", Page: true},
	{Code: "system:job:update", Module: "定时任务", Title: "编辑任务"},
	{Code: "system:job:run", Module: "定时任务", Title: "执行一次"},
	{Code: "system:job:log:list", Module: "定时任务", Title: "查看执行日志"},
	{Code: "system:settings:read", Module: "系统设置", Title: "查看附件与通知配置", SuperAdminOnly: true},
	{Code: "system:settings:update", Module: "系统设置", Title: "修改附件与通知配置", SuperAdminOnly: true},
	{Code: "open:application:manage", Module: "应用管理", Title: "管理开放平台应用", Page: true, SuperAdminOnly: true},
}

func Permissions() []Permission { return slices.Clone(registry) }

func Assignable(code string) bool {
	for _, permission := range registry {
		if permission.Code == code {
			return !permission.SuperAdminOnly
		}
	}
	return false
}

type Access struct {
	Permissions      []string `json:"permissions"`
	IsSuperAdmin     bool     `json:"is_super_admin"`
	CanAccessConsole bool     `json:"can_access_console"`
}

// EffectiveAccess is called inside the caller's authorization snapshot.
func EffectiveAccess(tx *gorm.DB, userID int64) (Access, error) {
	var rows []struct {
		Super          bool
		PermissionCode string
	}
	err := tx.Raw(`SELECT DISTINCT r.code='SUPER_ADMIN' AS super, COALESCE(p.permission_code,'') AS permission_code
 FROM sys_user_role ur JOIN sys_role r ON r.id=ur.role_id
 LEFT JOIN sys_role_permission p ON p.role_id=r.id
 WHERE ur.user_id=? AND r.status='ENABLED' AND NOT r.disallow_console`, userID).Scan(&rows).Error
	if err != nil {
		return Access{}, err
	}
	access := Access{Permissions: []string{}}
	granted := make(map[string]bool, len(rows))
	for _, row := range rows {
		access.IsSuperAdmin = access.IsSuperAdmin || row.Super
		granted[row.PermissionCode] = true
	}
	for _, p := range registry {
		if access.IsSuperAdmin || (!p.SuperAdminOnly && granted[p.Code]) {
			access.Permissions = append(access.Permissions, p.Code)
			access.CanAccessConsole = access.CanAccessConsole || p.Page
		}
	}
	slices.Sort(access.Permissions)
	return access, nil
}

func (s *Service) Access(ctx context.Context, account Account) (Access, error) {
	defer requestlog.Record(ctx, requestlog.Authorization, time.Now())
	var access Access
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := CheckAccount(tx, account); err != nil {
			return err
		}
		var err error
		access, err = EffectiveAccess(tx, account.ID)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return access, err
}
