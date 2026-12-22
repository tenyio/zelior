package system

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/settings"
)

const (
	AttachmentList         = "content:attachment:list"
	AttachmentUpload       = "content:attachment:upload"
	AttachmentUpdate       = "content:attachment:update"
	AttachmentDetach       = "content:attachment:detach"
	S3List                 = "content:s3:list"
	S3Associate            = "content:s3:associate"
	AttachmentDelete       = "content:attachment:delete"
	AttachmentGroupManage  = "content:attachment:group"
	AttachmentPolicyManage = "content:attachment:policy"
	MaxAttachmentSize      = 128 << 20
	// The baseline seeds this identity before any custom policies can be added.
	builtinLocalPolicyID = 1
)

var ErrBuiltinPolicy = errors.New("built-in storage policy cannot be deleted")

type Attachment struct {
	S3New      bool      `json:"s3_new,omitempty" gorm:"column:s3_new"`
	S3ETag     string    `json:"s3_etag,omitempty" gorm:"column:s3_etag"`
	S3Problem  string    `json:"s3_problem,omitempty" gorm:"column:s3_problem"`
	S3Detached bool      `json:"s3_detached,omitempty"`
	S3Path     string    `json:"s3_path,omitempty" gorm:"column:s3_path"`
	ID         int64     `json:"id,string"`
	Name       string    `json:"name"`
	PublicPath string    `json:"public_path"`
	ObjectKey  string    `json:"object_key"`
	MediaType  string    `json:"media_type"`
	SizeBytes  int64     `json:"size_bytes"`
	PolicyID   int64     `json:"policy_id,string"`
	GroupID    *int64    `json:"group_id,string"`
	Uploader   string    `json:"uploader"`
	CreatedAt  time.Time `json:"created_at"`
	Version    int64     `json:"version"`
}
type AttachmentFolder struct {
	Builtin    bool               `gorm:"-" json:"builtin,omitempty"`
	Options    PolicyOptions      `gorm:"serializer:json" json:"options"`
	Connection string             `json:"-"`
	Custom     *StorageConnection `gorm:"-" json:"custom,omitempty"`
	Configured bool               `gorm:"-" json:"configured"`
	ID         int64              `json:"id,string"`
	Name       string             `json:"name"`
	Provider   string             `json:"provider,omitempty"`
	Prefix     string             `json:"prefix,omitempty"`
	Version    int64              `json:"version"`
	Count      int64              `json:"count"`
}
type Library struct {
	S3Warnings   []string           `json:"s3_warnings,omitempty"`
	Month        string             `json:"month,omitempty"`
	CurrentMonth string             `json:"current_month,omitempty"`
	AdminPolicy  *int64             `json:"admin_policy,string"`
	AdminGroup   *int64             `json:"admin_group,string"`
	CanStoreKeys bool               `json:"can_store_keys"`
	Files        []Attachment       `json:"files"`
	Groups       []AttachmentFolder `json:"groups"`
	Policies     []AttachmentFolder `json:"policies"`
	Uploaders    []string           `json:"uploaders"`
	Total        int64              `json:"total"`
	Minio        bool               `json:"minio"`
}
type FileFilter struct {
	Q        string `form:"q" binding:"max=128"`
	Group    string `form:"group" binding:"omitempty,number,max=18"`
	Policy   string `form:"policy" binding:"omitempty,number,max=18"`
	Media    string `form:"type" binding:"omitempty,oneof=image video audio other"`
	Uploader string `form:"uploader" binding:"max=64"`
	Sort     string `form:"sort" binding:"omitempty,oneof=newest oldest largest smallest name"`
	Page     int    `form:"page,default=1" binding:"min=1,max=1000000"`
	Size     int    `form:"page_size,default=20" binding:"min=1,max=100"`
}

func (m Content) Library(ctx context.Context, actor auth.Account, f FileFilter) (Library, error) {
	out := Library{Files: []Attachment{}, Groups: []AttachmentFolder{}, Policies: []AttachmentFolder{}, Uploaders: []string{}}
	err := readAuthorized(m.DB, ctx, actor, AttachmentList, func(tx *gorm.DB) error {
		d, err := settings.In(tx).Attachment()
		if err != nil {
			return err
		}
		out.AdminPolicy = d.AdminPolicy
		out.AdminGroup = d.AdminGroup
		if err := tx.Raw("SELECT g.*,count(a.id) AS count FROM site_attachment_group g LEFT JOIN site_attachment a ON a.group_id=g.id AND NOT a.is_avatar AND NOT a.s3_detached GROUP BY g.id ORDER BY g.id").Scan(&out.Groups).Error; err != nil {
			return err
		}
		if err := tx.Raw("SELECT p.*,COALESCE(a.count,0) AS count FROM storage_policy_config p LEFT JOIN (SELECT policy_id,count(*) AS count FROM site_attachment WHERE NOT is_avatar AND NOT s3_detached GROUP BY policy_id) a ON a.policy_id=p.id ORDER BY p.id").Scan(&out.Policies).Error; err != nil {
			return err
		}
		manage := auth.Authorize(tx, actor, AttachmentPolicyManage) == nil
		if manage {
			out.CanStoreKeys = m.Storage.policies.available()
		}
		for i := range out.Policies {
			p := &out.Policies[i]
			p.Builtin = p.ID == builtinLocalPolicyID
			p.Configured = p.Provider == "local"
			if p.Connection != "" {
				c, err := m.Storage.decode(p.Connection)
				p.Configured = err == nil && validEndpoint(c.Endpoint)
				out.Minio = out.Minio || p.Configured
				if manage && err == nil {
					c.AccessKey = ""
					c.SecretKey = ""
					p.Custom = &c
				}
			}
		}
		if err := tx.Raw("SELECT DISTINCT u.username FROM site_attachment a JOIN sys_user u ON u.id=a.uploader_id WHERE NOT a.is_avatar AND NOT a.s3_detached ORDER BY u.username").Scan(&out.Uploaders).Error; err != nil {
			return err
		}
		query := tx.Table("site_attachment a").Where("NOT a.is_avatar AND NOT a.s3_detached").Joins("LEFT JOIN sys_user u ON u.id=a.uploader_id")
		return scanFiles(query, f, &out, "a.*")
	})
	return out, err
}

func scanFiles(query *gorm.DB, f FileFilter, out *Library, columns string) error {
	if f.Group == "0" {
		query = query.Where("a.group_id IS NULL")
	} else if f.Group != "" && out.Month != "" {
		// The selected S3 group doubles as the destination for new objects.
		query = query.Where("(a.group_id=? OR a.s3_new)", f.Group)
	} else if f.Group != "" {
		query = query.Where("a.group_id=?", f.Group)
	}
	if f.Policy != "" {
		query = query.Where("a.policy_id=?", f.Policy)
	}
	if f.Q != "" {
		query = query.Where("a.name ILIKE ? ESCAPE '!'", literalContains(f.Q))
	}
	if f.Uploader != "" {
		query = query.Where("u.username=?", f.Uploader)
	}
	if f.Media == "other" {
		query = query.Where("split_part(a.media_type,'/',1) NOT IN ('image','video','audio')")
	} else if f.Media != "" {
		query = query.Where("split_part(a.media_type,'/',1)=?", f.Media)
	}
	if err := query.Count(&out.Total).Error; err != nil {
		return err
	}
	order := map[string]string{"oldest": "a.id", "largest": "a.size_bytes DESC,a.id", "smallest": "a.size_bytes,a.id", "name": "a.name,a.id"}[f.Sort]
	if order == "" {
		order = "a.id DESC"
	}
	if out.Month != "" {
		// Unregistered objects have no attachment ID. Use the object timestamp
		// and a deterministic tie-breaker across policies and nested directories.
		switch f.Sort {
		case "oldest":
			order = "a.created_at"
		case "", "newest":
			order = "a.created_at DESC"
		}
		order += ",a.policy_id,a.s3_path"
	}
	return query.Select(columns + ",COALESCE(u.username,'') AS uploader").Order(order).Limit(f.Size).Offset((f.Page - 1) * f.Size).Scan(&out.Files).Error
}

type FolderInput struct {
	Options     *PolicyOptions     `json:"options"`
	Connection  *StorageConnection `json:"connection"`
	Name        string             `json:"name"`
	Provider    string             `json:"provider"`
	Prefix      string             `json:"prefix"`
	Version     int64              `json:"version"`
	DeleteFiles bool               `json:"delete_files"`
	FileCount   int64              `json:"file_count"`
}

func queueDeletion(tx *gorm.DB, where string, args ...any) error {
	return tx.Exec(`INSERT INTO site_object_cleanup(object_key,provider,path,connection)
 SELECT a.object_key,p.provider,a.storage_path,p.connection FROM site_attachment a JOIN storage_policy_config p ON p.id=a.policy_id WHERE `+where, args...).Error
}
func (m Content) Folder(ctx context.Context, a auth.Account, req, op string, id int64, in FolderInput, remove bool) (int64, error) {
	policy := op == AttachmentPolicyManage
	table, target := "site_attachment_group", "ATTACHMENT_GROUP"
	var recovery *policyRecovery
	if policy {
		table, target = "site_storage_policy", "STORAGE_POLICY"
		if !remove && id != 0 && in.Connection.suppliedKeys() {
			var err error
			recovery, err = m.preparePolicyRecovery(ctx, a, id, in)
			if err != nil {
				return 0, err
			}
		}
	}
	err := m.write(ctx, a, req, op, target, func(tx *gorm.DB) (int64, error) {
		in.Name = strings.TrimSpace(in.Name)
		if !remove && !validText(in.Name, 80) {
			return 0, ErrContentInput
		}
		if id == 0 {
			if policy {
				return m.savePolicy(tx, id, in, nil)
			} else if err := tx.Raw("INSERT INTO site_attachment_group(name) VALUES(?) RETURNING id", in.Name).Row().Scan(&id); err != nil {
				return 0, err
			}
			return id, nil
		}
		if in.Version < 1 {
			return 0, ErrContentInput
		}
		if !remove {
			if policy {
				return m.savePolicy(tx, id, in, recovery)
			}
			return id, affected(tx.Exec("UPDATE "+table+" SET name=?,version=version+1 WHERE id=? AND version=?", in.Name, id, in.Version))
		}
		if err := affected(tx.Raw("SELECT id FROM "+table+" WHERE id=? AND version=? FOR UPDATE", id, in.Version).Scan(new(int64))); err != nil {
			return 0, err
		}
		if policy && id == builtinLocalPolicyID {
			return 0, ErrBuiltinPolicy
		}
		if err := checkDefault(tx, policy, id); err != nil {
			return 0, err
		}
		if policy {
			var used bool
			if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM site_attachment WHERE policy_id=?)", id).Row().Scan(&used); err != nil {
				return 0, err
			}
			if used {
				return 0, ErrContentUsed
			}
		} else if in.DeleteFiles {
			if err := auth.Authorize(tx, a, AttachmentDelete); err != nil {
				return 0, err
			}
			var ids []int64
			if err := tx.Raw("SELECT id FROM site_attachment WHERE group_id=? AND NOT s3_detached ORDER BY id FOR UPDATE", id).Scan(&ids).Error; err != nil {
				return 0, err
			}
			if int64(len(ids)) != in.FileCount {
				return 0, ErrContentVersion
			}
			for _, fileID := range ids {
				if err := auditWrite(tx, req, a.ID, AttachmentDelete, "ATTACHMENT", fileID, time.Now()); err != nil {
					return 0, err
				}
			}
			if err := queueDeletion(tx, "a.group_id=? AND NOT a.s3_detached", id); err != nil {
				return 0, err
			}
			if err := tx.Exec("DELETE FROM site_attachment WHERE group_id=? AND NOT s3_detached", id).Error; err != nil {
				return 0, err
			}
		}
		// Detached S3 objects survive even when the visible files of a group are deleted.
		if !policy {
			if err := tx.Exec("UPDATE site_attachment SET group_id=NULL,version=version+1 WHERE group_id=?", id).Error; err != nil {
				return 0, err
			}
		}
		if err := affected(tx.Exec("DELETE FROM "+table+" WHERE id=?", id)); err != nil {
			return 0, err
		}
		if policy {
			return id, settings.In(tx).DeletePolicySecret(id)
		}
		return id, nil
	})
	return id, err
}

func groupExists(tx *gorm.DB, group *int64) error {
	if group == nil {
		return nil
	}
	return affected(tx.Raw("SELECT id FROM site_attachment_group WHERE id=? FOR KEY SHARE", *group).Scan(new(int64)))
}

func fileNameOK(name string) bool {
	return validText(name, 255) && !strings.ContainsAny(name, "/\\") && name != "." && name != ".."
}

func (m Content) CheckUpload(ctx context.Context, a auth.Account) error {
	return readAuthorized(m.DB, ctx, a, AttachmentUpload, func(*gorm.DB) error { return nil })
}

func (m Content) Upload(ctx context.Context, a auth.Account, req, name string, policy int64, group *int64, file io.ReadSeeker, size int64) (Attachment, error) {
	return m.upload(ctx, a, req, name, policy, group, file, size, "")
}
func (m Content) upload(ctx context.Context, a auth.Account, req, name string, policy int64, group *int64, file io.ReadSeeker, size int64, purpose string) (Attachment, error) {
	op := AttachmentUpload
	var defaults UploadDefaults
	if purpose != "" {
		op = PersonalUpload
	}
	var item Attachment
	name = strings.TrimSpace(name)
	if !fileNameOK(name) || size <= 0 || size > MaxAttachmentSize {
		return item, ErrContentInput
	}
	var sniff [512]byte
	n, err := io.ReadFull(file, sniff[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return item, err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return item, err
	}
	media := http.DetectContentType(sniff[:n])
	key := rand.Text()
	created := time.Now()
	var storagePath, directory string
	var location attachmentLocation
	var store AttachmentFolder
	// Reserve cleanup before touching storage. A crash or rollback leaves a
	// timed reservation, never a public file. Reauthorize after the transfer.
	err = m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := authorizeContent(tx, a, op); err != nil {
			return err
		}
		if op == PersonalUpload {
			var err error
			defaults, err = settings.In(tx).Attachment()
			if err != nil {
				return err
			}
			id := defaults.PersonalPolicy
			group = defaults.PersonalGroup
			if purpose == "avatar" {
				id = defaults.AvatarPolicy
				group = nil
			}
			if id == nil {
				return auth.ErrForbidden
			}
			policy = *id
		}
		if err := groupExists(tx, group); err != nil {
			return err
		}
		if err := affected(tx.Raw("SELECT * FROM storage_policy_config WHERE id=? FOR KEY SHARE", policy).Scan(&store)); err != nil {
			return err
		}
		if op == PersonalUpload && !m.available(store) {
			return ErrStorage
		}
		if store.Provider == "minio" && store.Connection == "" {
			return ErrStorage
		}
		var err error
		directory, err = uploadDirectory(store.Prefix, created)
		if err != nil {
			return err
		}
		storagePath = path.Join(directory, key)
		if store.Provider == "minio" {
			location, err = store.Options.location(tx, directory, name, created)
			if err != nil {
				return err
			}
			storagePath = location.objectPath
		}
		return tx.Exec("INSERT INTO site_object_cleanup(object_key,provider,path,connection,due_at) VALUES(?,?,?,?,now()+interval '1 hour')", key, store.Provider, storagePath, store.Connection).Error
	})
	if err != nil {
		return item, err
	}
	// Shorten the reservation on a known failure. If the final write actually
	// committed, it already removed this unique reservation in its transaction.
	committed := false
	defer func() {
		if !committed {
			cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer stop()
			_ = m.DB.WithContext(cleanup).Exec("UPDATE site_object_cleanup SET due_at=now() WHERE object_key=?", key).Error
		}
	}()
	uploadCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	backend, err := m.Storage.resolve(store.Connection)
	if err != nil {
		return item, err
	}
	if err = backend.put(uploadCtx, store.Provider, storagePath, key, media, file, size); err != nil {
		if errors.Is(err, ErrDuplicateFile) {
			return item, err
		}
		return item, ErrStorage
	}
	err = m.write(uploadCtx, a, req, op, "ATTACHMENT", func(tx *gorm.DB) (int64, error) {
		if err := groupExists(tx, group); err != nil {
			return 0, err
		}
		if err := affected(tx.Raw("SELECT id FROM site_storage_policy WHERE id=? AND version=? FOR UPDATE", policy, store.Version).Scan(new(int64))); err != nil {
			return 0, err
		}
		if op == PersonalUpload {
			if err := settings.In(tx).LockAttachment(defaults.Version); err != nil {
				return 0, err
			}
		}
		// Local storage keeps an opaque filesystem key and allocates the public
		// name only once the file is ready to publish.
		if store.Provider == "local" {
			local, err := store.Options.location(tx, directory, name, created)
			if err != nil {
				return 0, err
			}
			location = local
		}
		if err := affected(tx.Exec("DELETE FROM site_object_cleanup WHERE object_key=?", key)); err != nil {
			return 0, err
		}
		err := tx.Raw("INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id,group_id,uploader_id,created_at,public_path,storage_path,is_avatar) VALUES(?,?,?,?,?,?,?,?,?,?,?) RETURNING *", location.name, key, media, size, policy, group, a.ID, created, location.publicPath, storagePath, purpose == "avatar").Scan(&item).Error
		if err == nil && purpose == "avatar" {
			err = tx.Exec("INSERT INTO site_user_avatar(user_id,attachment_id) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET attachment_id=excluded.attachment_id", a.ID, item.ID).Error
		}
		return item.ID, err
	})
	committed = err == nil
	return item, err
}

type FileSelection struct {
	ID      int64 `json:"id,string"`
	Version int64 `json:"version"`
}
type FileChange struct {
	Items   []FileSelection `json:"items" binding:"required,min=1,max=100"`
	GroupID *int64          `json:"group_id,string"`
	Name    string          `json:"name"`
}

func (m Content) ChangeFiles(ctx context.Context, a auth.Account, req, op string, in FileChange) error {
	return m.write(ctx, a, req, op, "ATTACHMENT", func(tx *gorm.DB) (int64, error) {
		return changeFiles(tx, a, req, op, in)
	})
}

func changeFiles(tx *gorm.DB, a auth.Account, req, op string, in FileChange) (int64, error) {
	if len(in.Items) < 1 || len(in.Items) > 100 {
		return 0, ErrContentInput
	}
	if op == AttachmentUpdate {
		if in.Name != "" {
			in.Name = strings.TrimSpace(in.Name)
			if !fileNameOK(in.Name) || len(in.Items) != 1 {
				return 0, ErrContentInput
			}
		} else if err := groupExists(tx, in.GroupID); err != nil {
			return 0, err
		}
	}
	if op == AttachmentDetach || op == S3Associate {
		if in.Name != "" || in.GroupID != nil {
			return 0, ErrContentInput
		}
		page := AttachmentList
		if op == S3Associate {
			page = S3List
		}
		if err := auth.Authorize(tx, a, page); err != nil {
			return 0, err
		}
	}
	seen := map[int64]int64{}
	ids := make([]int64, 0, len(in.Items))
	for _, item := range in.Items {
		if item.ID <= 0 || item.Version <= 0 || seen[item.ID] != 0 {
			return 0, ErrContentInput
		}
		seen[item.ID] = item.Version
		ids = append(ids, item.ID)
	}
	var rows []FileSelection
	where := "NOT is_avatar AND s3_detached=? AND id IN ?"
	if op == AttachmentDetach || op == S3Associate {
		where += " AND policy_id IN (SELECT id FROM site_storage_policy WHERE provider='minio')"
	}
	if err := tx.Raw("SELECT id,version FROM site_attachment WHERE "+where+" ORDER BY id FOR UPDATE", op == S3Associate, ids).Scan(&rows).Error; err != nil {
		return 0, err
	}
	if len(rows) != len(ids) {
		return 0, ErrContentVersion
	}
	for _, row := range rows {
		if row.Version != seen[row.ID] {
			return 0, ErrContentVersion
		}
	}
	switch {
	case op == AttachmentDetach || op == S3Associate:
		if err := tx.Exec("UPDATE site_attachment SET s3_detached=?, version=version+1 WHERE id IN ?", op == AttachmentDetach, ids).Error; err != nil {
			return 0, err
		}
	case op == AttachmentDelete:
		if err := queueDeletion(tx, "a.id IN ?", ids); err != nil {
			return 0, err
		}
		if err := tx.Exec("DELETE FROM site_attachment WHERE id IN ?", ids).Error; err != nil {
			return 0, err
		}
	case in.Name != "":
		if err := tx.Exec("UPDATE site_attachment SET name=?,version=version+1 WHERE id=?", in.Name, ids[0]).Error; err != nil {
			return 0, err
		}
	default:
		if err := tx.Exec("UPDATE site_attachment SET group_id=?,version=version+1 WHERE id IN ?", in.GroupID, ids).Error; err != nil {
			return 0, err
		}
	}
	for _, id := range ids[1:] {
		if err := auditWrite(tx, req, a.ID, op, "ATTACHMENT", id, time.Now()); err != nil {
			return 0, err
		}
	}
	return ids[0], nil
}

func (m Content) PublicFile(ctx context.Context, key string) (Attachment, io.ReadSeekCloser, error) {
	var item Attachment
	var store AttachmentFolder
	lookup := "a.object_key=?"
	if strings.HasPrefix(key, "/") {
		lookup = "a.public_path=?"
	} else if !entryIdentifier.MatchString(key) {
		return item, nil, ErrContentMissing
	}
	var storagePath string
	row := m.DB.WithContext(ctx).Raw("SELECT a.object_key,a.name,a.media_type,a.created_at,p.provider,a.storage_path,p.connection FROM site_attachment a JOIN storage_policy_config p ON p.id=a.policy_id WHERE "+lookup, key).Row()
	if err := row.Scan(&item.ObjectKey, &item.Name, &item.MediaType, &item.CreatedAt, &store.Provider, &storagePath, &store.Connection); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return item, nil, ErrContentMissing
		}
		return item, nil, err
	}
	backend, err := m.Storage.resolve(store.Connection)
	if err != nil {
		return item, nil, err
	}
	file, err := backend.open(ctx, store.Provider, storagePath)
	if err != nil {
		return item, nil, ErrStorage
	}
	return item, file, nil
}
