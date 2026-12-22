package settings

type UploadDefaults struct {
	AdminPolicy    *int64 `json:"admin_policy,string"`
	AdminGroup     *int64 `json:"admin_group,string"`
	PersonalPolicy *int64 `json:"personal_policy,string"`
	PersonalGroup  *int64 `json:"personal_group,string"`
	AvatarPolicy   *int64 `json:"avatar_policy,string"`
	Version        int64  `json:"version"`
}

func (s Store) Attachment() (UploadDefaults, error) {
	var d UploadDefaults
	err := affected(s.tx.Raw("SELECT * FROM upload_config").Scan(&d))
	return d, err
}

// Hold the revision until the transfer is committed, after reauthorization.
func (s Store) LockAttachment(version int64) error {
	return affected(s.tx.Raw("SELECT version FROM upload_config WHERE version=? FOR SHARE", version).Scan(new(int64)))
}

func (s Store) SaveAttachment(d UploadDefaults) error {
	return s.save("attachment", "upload", d.Version, map[string]any{
		"console":  map[string]any{"policy_id": d.AdminPolicy, "group_id": d.AdminGroup},
		"personal": map[string]any{"policy_id": d.PersonalPolicy, "group_id": d.PersonalGroup},
		"avatar":   map[string]any{"policy_id": d.AvatarPolicy},
	}, "")
}

type PersonalOptions struct {
	CanAvatar bool
	CanUpload bool
	SMS       bool
}

func (s Store) Personal() (PersonalOptions, error) {
	var out PersonalOptions
	err := affected(s.tx.Raw(`SELECT avatar_policy IS NOT NULL AS can_avatar,personal_policy IS NOT NULL AS can_upload,
 COALESCE((SELECT (value->>'enabled')::boolean FROM sys_config WHERE type='notification' AND key='sms'),false) AS sms FROM upload_config`).Scan(&out))
	return out, err
}
