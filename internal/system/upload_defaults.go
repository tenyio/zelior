package system

import (
	"context"
	"database/sql"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const (
	SettingsRead   = "system:settings:read"
	SettingsUpdate = "system:settings:update"
	PersonalUpload = "account:attachment:upload"
)

var ErrDefaultInUse = errors.New("upload default in use")

type UploadDefaults struct {
	AdminPolicy    *int64 `json:"admin_policy,string"`
	AdminGroup     *int64 `json:"admin_group,string"`
	PersonalPolicy *int64 `json:"personal_policy,string"`
	PersonalGroup  *int64 `json:"personal_group,string"`
	AvatarPolicy   *int64 `json:"avatar_policy,string"`
	Version        int64  `json:"version"`
}
type UploadChoice struct {
	AllowsImages bool   `json:"allows_images"`
	ID           int64  `json:"id,string"`
	Name         string `json:"name"`
	Available    bool   `json:"available"`
}
type UploadSettings struct {
	Defaults UploadDefaults `json:"defaults"`
	Groups   []UploadChoice `json:"groups"`
	Policies []UploadChoice `json:"policies"`
}

func (m Content) available(p AttachmentFolder) bool {
	if p.Options.Hidden {
		return false
	}
	if p.Provider == "local" {
		return true
	}
	s, err := m.Storage.resolve(p.Connection)
	return err == nil && s.client != nil
}
func (m Content) UploadSettings(ctx context.Context, a auth.Account) (UploadSettings, error) {
	out := UploadSettings{Groups: []UploadChoice{}, Policies: []UploadChoice{}}
	err := readAuthorized(m.DB, ctx, a, SettingsRead, func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT * FROM upload_config").Scan(&out.Defaults).Error; err != nil {
			return err
		}
		var rows []AttachmentFolder
		if err := tx.Raw("SELECT * FROM storage_policy_config ORDER BY id").Scan(&rows).Error; err != nil {
			return err
		}
		for _, p := range rows {
			out.Policies = append(out.Policies, UploadChoice{ID: p.ID, Name: p.Name, Available: m.available(p), AllowsImages: true})
		}
		return tx.Raw("SELECT id,name,true AS available FROM site_attachment_group ORDER BY id").Scan(&out.Groups).Error
	})
	return out, err
}
func (m Content) SaveDefaults(ctx context.Context, a auth.Account, req string, d UploadDefaults) error {
	return m.write(ctx, a, req, SettingsUpdate, "UPLOAD_DEFAULTS", func(tx *gorm.DB) (int64, error) {
		if d.PersonalPolicy == nil && d.PersonalGroup != nil {
			return 0, ErrContentInput
		}
		for _, g := range []*int64{d.AdminGroup, d.PersonalGroup} {
			if err := groupExists(tx, g); err != nil {
				return 0, err
			}
		}
		for _, id := range []*int64{d.AdminPolicy, d.PersonalPolicy, d.AvatarPolicy} {
			if id == nil {
				continue
			}
			var p AttachmentFolder
			if err := affected(tx.Raw("SELECT * FROM storage_policy_config WHERE id=? FOR SHARE", *id).Scan(&p)); err != nil {
				return 0, err
			}
			if !m.available(p) {
				return 0, ErrStorage
			}
		}
		return 1, saveConfig(tx, "attachment", "upload", d.Version, map[string]any{
			"console":  map[string]any{"policy_id": d.AdminPolicy, "group_id": d.AdminGroup},
			"personal": map[string]any{"policy_id": d.PersonalPolicy, "group_id": d.PersonalGroup},
			"avatar":   map[string]any{"policy_id": d.AvatarPolicy},
		}, "")
	})
}
func checkDefault(tx *gorm.DB, policy bool, id int64) error {
	predicate := "? IN (admin_group,personal_group)"
	if policy {
		predicate = "? IN (admin_policy,personal_policy,avatar_policy)"
	}
	var used bool
	if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM upload_config WHERE "+predicate+")", id).Row().Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrDefaultInUse
	}
	return nil
}

type PersonalOptions struct {
	Avatar    string `json:"avatar"`
	CanAvatar bool   `json:"can_avatar"`
	CanUpload bool   `json:"can_upload"`
	SMS       bool   `json:"sms"`
}

func (m Content) PersonalOptions(ctx context.Context, a auth.Account) (PersonalOptions, error) {
	var out PersonalOptions
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.CheckAccount(tx, a); err != nil {
			return err
		}
		return tx.Raw(`SELECT avatar_policy IS NOT NULL AS can_avatar,personal_policy IS NOT NULL AS can_upload,
 COALESCE((SELECT f.public_path FROM site_user_avatar v JOIN site_attachment f ON f.id=v.attachment_id WHERE v.user_id=?),'') AS avatar,
 COALESCE((SELECT (value->>'enabled')::boolean FROM sys_config WHERE type='notification' AND key='sms'),false) AS sms FROM upload_config`, a.ID).Scan(&out).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

func (m Content) UploadPersonal(ctx context.Context, a auth.Account, req, name, purpose string, file io.ReadSeeker, size int64) (Attachment, error) {
	if purpose != "avatar" && purpose != "personal" && purpose != "link-icon" {
		return Attachment{}, ErrContentInput
	}
	if purpose == "avatar" || purpose == "link-icon" {
		if size > 5<<20 {
			return Attachment{}, ErrPolicyLimit
		}
		cfg, _, err := image.DecodeConfig(file)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 {
			return Attachment{}, ErrPolicyMedia
		}
		if _, err = file.Seek(0, io.SeekStart); err != nil {
			return Attachment{}, err
		}
		if _, _, err = image.Decode(file); err != nil {
			return Attachment{}, ErrPolicyMedia
		}
		if _, err = file.Seek(0, io.SeekStart); err != nil {
			return Attachment{}, err
		}
	}
	return m.upload(ctx, a, req, name, 0, nil, file, size, purpose)
}
