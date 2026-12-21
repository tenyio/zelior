package system

import (
	"context"
	"encoding/json"
	"mime"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
	"zelior/internal/auth"
)

type S3Filter struct {
	FileFilter
	Month string `form:"month" binding:"omitempty,datetime=2006-01"`
	State string `form:"state" binding:"omitempty,oneof=linked detached new"`
}

// Only derive prefixes from the policy. Stop before the first variable
// subdirectory (such as a day); never fall back to listing the bucket root.
func s3MonthPrefix(pattern string, month time.Time) string {
	pattern = normalizeDirectory(pattern)
	var parts []string
	for _, part := range strings.Split(pattern, "/") {
		static := strings.NewReplacer("${year}", "", "${month}", "").Replace(part)
		if strings.Contains(static, "${") {
			break
		}
		parts = append(parts, part)
	}
	base := strings.Join(parts, "/")
	if !strings.Contains(base, "${year}") || !strings.Contains(base, "${month}") {
		return ""
	}
	dir, err := uploadDirectory(base, month)
	if err != nil || dir == "" {
		return ""
	}
	return dir + "/"
}

func s3Month(value string, now time.Time) (time.Time, error) {
	start, err := time.ParseInLocation("2006-01", value, now.Location())
	if err != nil || start.Year() < 1 || value > now.Format("2006-01") {
		return time.Time{}, ErrContentInput
	}
	return start, nil
}

type bucketEntry struct {
	Policy                                  int64
	Key, Name, Public, Media, ETag, Problem string
	Bytes                                   int64
	Modified                                time.Time
}

func objectPublicPath(key string) string {
	if len(key) > 1024 || path.Clean(key) != key || strings.Contains(key, "//") {
		return ""
	}
	public := PublicAttachmentPath("/" + key)
	if len(public) > 2600 {
		return ""
	}
	return public
}

func (m Content) scanBucket(ctx context.Context, p AttachmentFolder, prefix string, entries *[]bucketEntry) error {
	store, err := m.Storage.resolve(p.Connection)
	if err != nil || store.client == nil {
		return ErrStorage
	}
	opts := minio.ListObjectsOptions{Prefix: prefix, Recursive: true}
	for obj := range store.client.ListObjectsIter(ctx, store.bucket, opts) {
		if obj.Err != nil {
			return ErrStorage
		}
		if !strings.HasPrefix(obj.Key, prefix) || strings.HasSuffix(obj.Key, "/") || strings.ContainsRune(obj.Key, 0) {
			continue
		}
		entry := bucketEntry{Policy: p.ID, Key: obj.Key, Name: path.Base(obj.Key), Public: objectPublicPath(obj.Key), ETag: obj.ETag, Bytes: obj.Size, Modified: obj.LastModified, Media: mime.TypeByExtension(strings.ToLower(path.Ext(obj.Key)))}
		if entry.Media == "" {
			entry.Media = "application/octet-stream"
		}
		switch {
		case entry.Public == "":
			entry.Problem = "对象路径不符合附件公开地址规则"
		case obj.Size <= 0:
			entry.Problem = "空文件无法关联"
		case !validText(obj.ETag, 256):
			entry.Problem = "对象缺少有效的 ETag"
		}
		*entries = append(*entries, entry)
	}
	return ctx.Err()
}

func s3Policies(tx *gorm.DB) ([]AttachmentFolder, error) {
	var policies []AttachmentFolder
	err := tx.Raw("SELECT id,name,provider,prefix,connection,version FROM storage_policy_config WHERE provider='minio' ORDER BY id").Scan(&policies).Error
	return policies, err
}

// Scan outside the database transaction. Recheck permissions and policy
// versions in the same snapshot as the registration and group lookup.
func (m Content) S3Associations(ctx context.Context, actor auth.Account, f S3Filter) (Library, error) {
	now := time.Now()
	out := Library{Month: f.Month, CurrentMonth: now.Format("2006-01"), Files: []Attachment{}, Groups: []AttachmentFolder{}, Policies: []AttachmentFolder{}, Uploaders: []string{}}
	if out.Month == "" {
		out.Month = out.CurrentMonth
	}
	start, err := s3Month(out.Month, now)
	if err != nil {
		return out, err
	}
	var policies []AttachmentFolder
	err = readAuthorized(m.DB, ctx, actor, S3List, func(tx *gorm.DB) error {
		var e error
		policies, e = s3Policies(tx)
		return e
	})
	if err != nil {
		return out, err
	}
	entries := []bucketEntry{}
	var legacy []int64
	scanCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, p := range policies {
		if f.Policy != "" && f.Policy != strconv.FormatInt(p.ID, 10) {
			continue
		}
		prefix := s3MonthPrefix(p.Prefix, start)
		if prefix == "" {
			out.S3Warnings = append(out.S3Warnings, p.Name+" 的上传目录没有可定位的年月，仅显示已登记附件。")
			legacy = append(legacy, p.ID)
			continue
		}
		if err := m.scanBucket(scanCtx, p, prefix, &entries); err != nil {
			out.S3Warnings = append(out.S3Warnings, p.Name+" 未能完整扫描 "+prefix+"，请检查连接和列出对象权限后刷新。")
		}
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		return out, err
	}
	err = readAuthorized(m.DB, ctx, actor, S3List, func(tx *gorm.DB) error {
		current, err := s3Policies(tx)
		if err != nil {
			return err
		}
		if len(current) != len(policies) {
			return ErrContentVersion
		}
		for i, p := range current {
			if policies[i].ID != p.ID || policies[i].Version != p.Version {
				return ErrContentVersion
			}
			out.Policies = append(out.Policies, AttachmentFolder{ID: p.ID, Name: p.Name, Provider: p.Provider, Version: p.Version})
		}
		if err := tx.Raw("SELECT id,name FROM site_attachment_group ORDER BY id").Scan(&out.Groups).Error; err != nil {
			return err
		}
		rows := tx.Raw(s3Rows, string(raw), legacy, start, start.AddDate(0, 1, 0))
		query := tx.Table("(?) AS a", rows).Joins("LEFT JOIN sys_user u ON u.id=a.uploader_id")
		if err := query.Session(&gorm.Session{}).Where("u.username IS NOT NULL").Distinct("u.username").Order("u.username").Pluck("u.username", &out.Uploaders).Error; err != nil {
			return err
		}
		switch f.State {
		case "new":
			query = query.Where("a.s3_new")
		case "linked", "detached":
			query = query.Where("a.s3_detached=?", f.State == "detached")
		}
		return scanFiles(query, f.FileFilter, &out, "a.*")
	})
	return out, err
}

// The bucket is authoritative for month-based policies. Do not expose avatar
// objects or resurrect objects reserved for upload or pending cleanup.
const s3Rows = `
SELECT a.id, coalesce(a.name,o."Name") AS name,a.public_path,a.object_key,
       coalesce(a.media_type,o."Media") AS media_type,o."Bytes" AS size_bytes,
       o."Policy" AS policy_id,a.group_id,a.uploader_id,coalesce(a.created_at,o."Modified") AS created_at,a.version,
       o."Key" AS s3_path,coalesce(a.s3_detached,true) AS s3_detached,a.id IS NULL AS s3_new,
       CASE WHEN a.id IS NULL THEN o."ETag" END AS s3_etag,
       CASE WHEN a.id IS NOT NULL THEN ''
            WHEN occupied.id IS NOT NULL THEN '公开地址已被其他附件占用'
            ELSE o."Problem" END AS s3_problem
FROM jsonb_to_recordset(?::jsonb) AS o("Policy" bigint,"Key" text,"Name" text,"Public" text,"Media" text,"ETag" text,"Problem" text,"Bytes" bigint,"Modified" timestamptz)
LEFT JOIN site_attachment a ON a.policy_id=o."Policy" AND a.storage_path=o."Key"
LEFT JOIN site_attachment occupied ON occupied.public_path=o."Public"
WHERE NOT coalesce(a.is_avatar,false) AND NOT coalesce(occupied.is_avatar,false)
  AND NOT EXISTS(SELECT 1 FROM site_object_cleanup c WHERE c.provider='minio' AND c.path=o."Key")
UNION ALL
SELECT id,name,public_path,object_key,media_type,size_bytes,policy_id,group_id,uploader_id,created_at,version,
       storage_path,s3_detached,false,NULL,''
FROM site_attachment WHERE NOT is_avatar AND policy_id IN ? AND created_at>=? AND created_at<?`
