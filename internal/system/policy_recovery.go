package system

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
	"zelior/internal/auth"
)

// A successful bucket probe alone cannot establish that this is the old bucket.
// Use the previously saved direct address and the upload IDs written by Zelior.
type recoveryObject struct {
	ID, SizeBytes          int64
	StoragePath, ObjectKey string
}

type policyRecovery struct {
	original string
	domain   string
	objects  []recoveryObject
}

func recoveryObjects(tx *gorm.DB, id int64) ([]recoveryObject, error) {
	var objects []recoveryObject
	// Include avatars and detached files, which do not appear in the library count.
	err := tx.Raw("SELECT id,storage_path,object_key,size_bytes FROM site_attachment WHERE policy_id=? ORDER BY id", id).Scan(&objects).Error
	return objects, err
}

func (m Content) preparePolicyRecovery(ctx context.Context, a auth.Account, id int64, in FolderInput) (*policyRecovery, error) {
	var proof *policyRecovery
	err := readAuthorized(m.DB, ctx, a, AttachmentPolicyManage, func(tx *gorm.DB) error {
		var row AttachmentFolder
		if err := affected(tx.Raw("SELECT * FROM storage_policy_config WHERE id=? AND version=?", id, in.Version).Scan(&row)); err != nil {
			return err
		}
		if row.Provider != "minio" {
			return ErrContentInput
		}
		if in.Connection.AccessKey == "" || in.Connection.SecretKey == "" {
			return ErrPolicyCredentials
		}
		if _, err := m.Storage.decode(row.Connection); !errors.Is(err, ErrStorageKey) {
			return err
		}
		objects, err := recoveryObjects(tx, id)
		if err != nil {
			return err
		}
		proof = &policyRecovery{original: row.Connection, domain: row.Options.Domain, objects: objects}
		return nil
	})
	if err != nil || proof == nil {
		return nil, err
	}

	// No network requests while holding a database transaction. Never use a
	// replacement domain from the submitted options as evidence of identity.
	c := in.Connection
	c.normalizeEndpoint()
	if len(proof.objects) > 0 {
		u, err := url.Parse(proof.domain)
		if err != nil || !c.directBucket(proof.domain) || (c.Style == "path") != (u.Path == "/"+c.Bucket) {
			return nil, ErrPolicyRecovery
		}
	}
	details, err := m.Storage.connectionDetails(c, "", false)
	if err != nil {
		return nil, err
	}
	store, err := m.Storage.connect(details)
	if err != nil {
		return nil, err
	}
	check, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := store.checkBucket(check); err != nil {
		return nil, err
	}
	for _, obj := range proof.objects {
		info, err := store.client.StatObject(check, store.bucket, obj.StoragePath, minio.StatObjectOptions{})
		if err != nil || info.Size != obj.SizeBytes || info.Metadata.Get("X-Amz-Meta-Zelior-Id") != obj.ObjectKey {
			return nil, ErrPolicyRecovery
		}
	}
	return proof, nil
}

// The caller has locked the policy and checked its version and permissions.
func (proof *policyRecovery) recheck(tx *gorm.DB, row AttachmentFolder) error {
	if row.Connection != proof.original || row.Options.Domain != proof.domain || row.Provider != "minio" {
		return ErrContentVersion
	}
	objects, err := recoveryObjects(tx, row.ID)
	if err != nil {
		return err
	}
	if !slices.Equal(objects, proof.objects) {
		return ErrContentVersion
	}
	if len(objects) == 0 {
		return checkDefault(tx, true, row.ID)
	}
	return nil
}
