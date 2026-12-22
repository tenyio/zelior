package system

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const WorkspaceUpdate = "account:workspace:update"

var (
	ErrWorkspaceLayout  = errors.New("invalid workspace layout")
	ErrWorkspaceVersion = errors.New("workspace version conflict")
)

type WorkspaceWidget struct {
	ID     string   `json:"id"`
	Span   int      `json:"span,omitempty"`
	Height int      `json:"height,omitempty"`
	Hidden []string `json:"hidden,omitempty"`
	Limit  int      `json:"limit,omitempty"`
}

type DeviceLayout struct {
	Version int64             `json:"version"`
	Widgets []WorkspaceWidget `json:"widgets"`
}
type WorkspaceLayouts struct {
	Desktop DeviceLayout `json:"desktop"`
	Tablet  DeviceLayout `json:"tablet"`
	Mobile  DeviceLayout `json:"mobile"`
}
type LayoutChange struct {
	Version *int64            `json:"version" binding:"required,min=0"`
	Widgets []WorkspaceWidget `json:"widgets" binding:"required,max=7"`
}
type WorkspacePatch struct {
	Desktop *LayoutChange `json:"desktop,omitempty"`
	Tablet  *LayoutChange `json:"tablet,omitempty"`
	Mobile  *LayoutChange `json:"mobile,omitempty"`
}

var workspaceDefaults = []WorkspaceWidget{{ID: "users"}, {ID: "roles"}, {ID: "attachments"}, {ID: "logs"}, {ID: "shortcuts"}, {ID: "activity"}}
var workspaceWidgets = []string{"users", "roles", "attachments", "logs", "shortcuts", "activity", "monitor"}
var workspacePages = map[string]string{
	"attachments": AttachmentList, "s3-associations": S3List, "theme": SettingsRead, "system-settings": SettingsRead, "site-menus": SiteMenuList, "icons": SiteMenuList,
	"users": UserList, "roles": RoleList, "parameters": ParameterList, "dict-types": DictionaryList,
	"operation-logs": OperationLogList, "login-logs": LoginLogList, "monitor": "system:monitor:read",
	"jobs": JobList, "open-applications": "open:application:manage",
}

type workspaceAccess map[string]bool

func authorizeWorkspace(tx *gorm.DB, actor auth.Account) (workspaceAccess, error) {
	access, err := auth.EffectiveAccess(tx, actor.ID)
	if err != nil {
		return nil, err
	}
	if !access.CanAccessConsole {
		return nil, auth.ErrForbidden
	}
	allowed := workspaceAccess{"shortcuts": true, "activity": true}
	// Console admission requires a real page grant. Recheck it with Casbin
	// (including session validity) in the same policy snapshot.
	var page string
	for id, code := range workspacePages {
		if code == SettingsRead && !access.IsSuperAdmin {
			continue
		}
		if slices.Contains(access.Permissions, code) {
			allowed[id] = true
			page = code
		}
	}
	if page == "" {
		return nil, auth.ErrForbidden
	}
	allowed["logs"] = allowed["operation-logs"]
	return allowed, auth.Authorize(tx, actor, page)
}

func (a workspaceAccess) filter(widgets []WorkspaceWidget) []WorkspaceWidget {
	out := make([]WorkspaceWidget, 0, len(widgets))
	for _, w := range widgets {
		if !a[w.ID] {
			continue
		}
		w.Hidden = slices.DeleteFunc(slices.Clone(w.Hidden), func(id string) bool { return !a[id] })
		out = append(out, w)
	}
	return out
}

func (a workspaceAccess) validate(device string, change *LayoutChange) error {
	if change.Version == nil || *change.Version < 0 || change.Widgets == nil || len(change.Widgets) > len(workspaceWidgets) {
		return ErrWorkspaceLayout
	}
	seen := map[string]bool{}
	for _, w := range change.Widgets {
		if seen[w.ID] || !slices.Contains(workspaceWidgets, w.ID) {
			return ErrWorkspaceLayout
		}
		seen[w.ID] = true
		if !a[w.ID] {
			return auth.ErrForbidden
		}
		switch w.Span {
		case 0, 3, 6:
		case 2, 4:
			if device == "mobile" {
				return ErrWorkspaceLayout
			}
		default:
			return ErrWorkspaceLayout
		}
		if w.Height != 0 && (w.Height < 96 || w.Height > 720) {
			return ErrWorkspaceLayout
		}
		if w.Limit != 0 && (w.ID != "activity" || (w.Limit != 3 && w.Limit != 5 && w.Limit != 10)) {
			return ErrWorkspaceLayout
		}
		if w.ID != "shortcuts" && w.Hidden != nil {
			return ErrWorkspaceLayout
		}
		hidden := map[string]bool{}
		for _, id := range w.Hidden {
			if hidden[id] || workspacePages[id] == "" {
				return ErrWorkspaceLayout
			}
			if !a[id] {
				return auth.ErrForbidden
			}
			hidden[id] = true
		}
	}
	return nil
}

func loadWorkspace(tx *gorm.DB, id int64) (WorkspaceLayouts, error) {
	result := WorkspaceLayouts{Desktop: DeviceLayout{Widgets: workspaceDefaults}, Tablet: DeviceLayout{Widgets: workspaceDefaults}, Mobile: DeviceLayout{Widgets: workspaceDefaults}}
	var records []struct {
		Device  string
		Version int64
		Widgets string
	}
	if err := tx.Raw("SELECT device, version, widgets::text AS widgets FROM sys_workspace_layout WHERE user_id=?", id).Scan(&records).Error; err != nil {
		return result, err
	}
	for _, r := range records {
		layout := DeviceLayout{Version: r.Version}
		if err := json.Unmarshal([]byte(r.Widgets), &layout.Widgets); err != nil {
			return result, err
		}
		switch r.Device {
		case "desktop":
			result.Desktop = layout
		case "tablet":
			result.Tablet = layout
		case "mobile":
			result.Mobile = layout
		}
	}
	return result, nil
}

func (a workspaceAccess) visible(layout WorkspaceLayouts) WorkspaceLayouts {
	layout.Desktop.Widgets = a.filter(layout.Desktop.Widgets)
	layout.Tablet.Widgets = a.filter(layout.Tablet.Widgets)
	layout.Mobile.Widgets = a.filter(layout.Mobile.Widgets)
	return layout
}

func (u Users) Workspace(ctx context.Context, actor auth.Account) (WorkspaceLayouts, error) {
	var result WorkspaceLayouts
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		access, err := authorizeWorkspace(tx, actor)
		if err != nil {
			return err
		}
		data, err := loadWorkspace(tx, actor.ID)
		if err == nil {
			result = access.visible(data)
		}
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}

// Retain the user's previous choices for temporarily unavailable modules.
// Never trust the client to supply the hidden part of the saved layout.
func (a workspaceAccess) merge(previous DeviceLayout, rows []WorkspaceWidget) []WorkspaceWidget {
	if previous.Version == 0 {
		return rows
	}
	next := slices.Clone(rows)
	for index, old := range previous.Widgets {
		if !a[old.ID] {
			next = slices.Insert(next, min(index, len(next)), old)
		} else if old.ID == "shortcuts" {
			for i, w := range next {
				if w.ID == "shortcuts" {
					for _, id := range old.Hidden {
						if !a[id] {
							next[i].Hidden = append(next[i].Hidden, id)
						}
					}
				}
			}
		}
	}
	return next
}

func (u Users) UpdateWorkspace(ctx context.Context, actor auth.Account, requestID string, patch WorkspacePatch) (WorkspaceLayouts, error) {
	start := time.Now()
	var result WorkspaceLayouts
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		access, err := authorizeWorkspace(tx, actor)
		if err != nil {
			return err
		}
		if patch.Desktop == nil && patch.Tablet == nil && patch.Mobile == nil {
			return ErrWorkspaceLayout
		}
		current, err := loadWorkspace(tx, actor.ID)
		if err != nil {
			return err
		}
		// Always write in device order. A stale version rolls all changes back.
		save := func(device string, previous DeviceLayout, change *LayoutChange) error {
			if change == nil {
				return nil
			}
			if err := access.validate(device, change); err != nil {
				return err
			}
			if previous.Version != *change.Version {
				return ErrWorkspaceVersion
			}
			payload, err := json.Marshal(access.merge(previous, change.Widgets))
			if err != nil {
				return err
			}
			var write *gorm.DB
			if previous.Version == 0 {
				write = tx.Exec("INSERT INTO sys_workspace_layout(user_id,device,widgets) VALUES(?,?,?::jsonb) ON CONFLICT DO NOTHING", actor.ID, device, string(payload))
			} else {
				write = tx.Exec("UPDATE sys_workspace_layout SET widgets=?::jsonb,version=version+1,updated_at=now() WHERE user_id=? AND device=? AND version=?", string(payload), actor.ID, device, previous.Version)
			}
			if write.Error != nil {
				return write.Error
			}
			if write.RowsAffected != 1 {
				return ErrWorkspaceVersion
			}
			return nil
		}
		if err = save("desktop", current.Desktop, patch.Desktop); err != nil {
			return err
		}
		if err = save("tablet", current.Tablet, patch.Tablet); err != nil {
			return err
		}
		if err = save("mobile", current.Mobile, patch.Mobile); err != nil {
			return err
		}
		saved, err := loadWorkspace(tx, actor.ID)
		if err != nil {
			return err
		}
		result = access.visible(saved)
		return auditWrite(tx, requestID, actor.ID, WorkspaceUpdate, "USER", actor.ID, start)
	})
	return result, err
}
