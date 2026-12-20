package system

import (
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
	"zelior/internal/auth"
)

type S3Object struct {
	PolicyID      int64  `json:"policy_id,string"`
	PolicyVersion int64  `json:"policy_version"`
	Path          string `json:"path"`
	ETag          string `json:"etag"`
}

type S3Change struct {
	Items   []FileSelection `json:"items"`
	Objects []S3Object      `json:"objects"`
	Month   string          `json:"month"`
	GroupID *int64          `json:"group_id,string"`
	Name    string          `json:"name"`
}

// Read only a sample, just as for an upload. Never trust the supplied size,
// public URL or content type, and never update bucket ACLs or object metadata.
func (s ObjectStore) inspectS3(ctx context.Context, obj S3Object) (Attachment, error) {
	var file Attachment
	info, err := s.client.StatObject(ctx, s.bucket, obj.Path, minio.StatObjectOptions{})
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return file, ErrContentVersion
	}
	if err != nil {
		return file, ErrStorage
	}
	if info.ETag != obj.ETag || info.Size <= 0 {
		return file, ErrContentVersion
	}
	opts := minio.GetObjectOptions{}
	if err := opts.SetMatchETag(info.ETag); err != nil {
		return file, ErrStorage
	}
	if err := opts.SetRange(0, 511); err != nil {
		return file, ErrStorage
	}
	reader, err := s.client.GetObject(ctx, s.bucket, obj.Path, opts)
	if err != nil {
		return file, ErrStorage
	}
	defer reader.Close()
	sample := make([]byte, min(info.Size, 512))
	if _, err := io.ReadFull(reader, sample); err != nil {
		switch minio.ToErrorResponse(err).StatusCode {
		case http.StatusNotFound, http.StatusPreconditionFailed:
			return file, ErrContentVersion
		}
		return file, ErrStorage
	}
	return Attachment{PolicyID: obj.PolicyID, Name: path.Base(obj.Path), S3Path: obj.Path, PublicPath: objectPublicPath(obj.Path), ObjectKey: rand.Text(), CreatedAt: info.LastModified, SizeBytes: info.Size, MediaType: http.DetectContentType(sample)}, nil
}

func (m Content) AssociateS3(ctx context.Context, a auth.Account, req string, in S3Change) error {
	n := len(in.Items) + len(in.Objects)
	if n < 1 || n > 100 || in.Name != "" || (in.GroupID != nil && (*in.GroupID <= 0 || len(in.Objects) == 0)) {
		return ErrContentInput
	}
	restore := FileChange{Items: in.Items}
	if len(in.Objects) == 0 {
		return m.ChangeFiles(ctx, a, req, S3Associate, restore)
	}
	month, err := s3Month(in.Month, time.Now())
	if err != nil {
		return err
	}

	stores := map[int64]ObjectStore{}
	var policies []AttachmentFolder
	err = readAuthorized(m.DB, ctx, a, S3List, func(tx *gorm.DB) error {
		if err := auth.Authorize(tx, a, S3Associate); err != nil {
			return err
		}
		all, err := s3Policies(tx)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, p := range all {
			prefix := s3MonthPrefix(p.Prefix, month)
			for _, obj := range in.Objects {
				if obj.PolicyID != p.ID {
					continue
				}
				if obj.PolicyVersion != p.Version {
					return ErrContentVersion
				}
				if prefix == "" || !strings.HasPrefix(obj.Path, prefix) || objectPublicPath(obj.Path) == "" || !validText(obj.ETag, 256) || seen[obj.Path] {
					return ErrContentInput
				}
				seen[obj.Path] = true
				if _, ok := stores[p.ID]; !ok {
					store, err := m.Storage.resolve(p.Connection)
					if err != nil || store.client == nil {
						return ErrStorage
					}
					stores[p.ID] = store
					policies = append(policies, p)
				}
			}
		}
		if len(seen) != len(in.Objects) {
			return ErrContentInput
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Lock policies and URLs in a stable order. Do all network I/O first.
	slices.SortFunc(in.Objects, func(x, y S3Object) int { return strings.Compare(x.Path, y.Path) })
	files := make([]Attachment, len(in.Objects))
	inspect, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var inspectErr error
	slots := make(chan struct{}, 6)
	for i, obj := range in.Objects {
		slots <- struct{}{}
		if inspect.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			file, err := stores[obj.PolicyID].inspectS3(inspect, obj)
			if err != nil {
				once.Do(func() { inspectErr = err; cancel() })
				return
			}
			files[i] = file
		})
	}
	wg.Wait()
	if inspectErr != nil {
		return inspectErr
	}
	if inspect.Err() != nil {
		return ErrStorage
	}
	return m.write(ctx, a, req, S3Associate, "ATTACHMENT", func(tx *gorm.DB) (int64, error) {
		if err := auth.Authorize(tx, a, S3List); err != nil {
			return 0, err
		}
		if err := groupExists(tx, in.GroupID); err != nil {
			return 0, err
		}
		for _, p := range policies {
			if err := affected(tx.Raw("SELECT id FROM site_storage_policy WHERE id=? AND version=? AND provider='minio' FOR UPDATE", p.ID, p.Version).Scan(new(int64))); err != nil {
				return 0, err
			}
		}
		var first int64
		if len(restore.Items) > 0 {
			id, err := changeFiles(tx, a, req, S3Associate, restore)
			if err != nil {
				return 0, err
			}
			first = id
		}
		for _, file := range files {
			taken, err := attachmentPathTaken(tx, file.PublicPath, file.S3Path)
			if err != nil {
				return 0, err
			}
			if taken {
				return 0, ErrContentVersion
			}
			var id int64
			err = affected(tx.Raw(`INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id,group_id,uploader_id,created_at,public_path,storage_path)
				SELECT ?,?,?,?,?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM site_attachment WHERE policy_id=? AND storage_path=?) RETURNING id`,
				file.Name, file.ObjectKey, file.MediaType, file.SizeBytes, file.PolicyID, in.GroupID, a.ID, file.CreatedAt, file.PublicPath, file.S3Path, file.PolicyID, file.S3Path).Scan(&id))
			if err != nil {
				return 0, err
			}
			if first == 0 {
				first = id
			} else if err := auditWrite(tx, req, a.ID, S3Associate, "ATTACHMENT", id, time.Now()); err != nil {
				return 0, err
			}
		}
		return first, nil
	})
}
