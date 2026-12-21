package system

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/minio/minio-go/v7"
)

type ObjectStore struct {
	Dir                     string
	client                  *minio.Client
	bucket                  string
	policies, notifications credentialVault
	transport               http.RoundTripper
}

// Allow self-hosted MinIO, including local development, but never dial
// link-local services. Check the resolved address at connect time too.
func storageAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsGlobalUnicast()
}
func storageTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	dialer := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(address)
		if err != nil || !storageAddress(target.Addr()) {
			return ErrEndpoint
		}
		return nil
	}}
	transport.DialContext = dialer.DialContext
	transport.Proxy = nil
	return transport
}

func NewObjectStore(dir string) ObjectStore {
	if dir == "" {
		dir = "data/attachments"
	}
	return ObjectStore{Dir: dir, transport: storageTransport()}
}

func (s ObjectStore) put(ctx context.Context, provider, key, id, media string, file io.Reader, size int64) error {
	if provider == "minio" {
		if s.client == nil {
			return ErrStorage
		}
		opts := minio.PutObjectOptions{ContentType: "application/octet-stream", UserMetadata: map[string]string{"Zelior-Id": id}}
		if strings.HasPrefix(media, "image/") || strings.HasPrefix(media, "video/") || strings.HasPrefix(media, "audio/") {
			opts.ContentType = media
		}
		// A bucket can already contain files that are not managed by Zelior.
		opts.SetMatchETagExcept("*")
		_, err := s.client.PutObject(ctx, s.bucket, key, file, size, opts)
		if minio.ToErrorResponse(err).StatusCode == http.StatusPreconditionFailed {
			return ErrDuplicateFile
		}
		return err
	}
	if err := os.MkdirAll(s.Dir, 0750); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = root.MkdirAll(filepath.FromSlash(path.Dir(key)), 0750); err != nil {
		return err
	}
	out, err := root.OpenFile(filepath.FromSlash(key), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0640)
	if err != nil {
		return err
	}
	_, copyErr := io.CopyN(out, file, size)
	return errors.Join(copyErr, out.Close())
}
func (s ObjectStore) open(ctx context.Context, provider, key string) (io.ReadSeekCloser, error) {
	if provider == "minio" {
		if s.client == nil {
			return nil, ErrStorage
		}
		obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
		if err != nil {
			return nil, err
		}
		if _, err = obj.Stat(); err != nil {
			obj.Close()
			return nil, err
		}
		return obj, nil
	}
	return os.OpenInRoot(s.Dir, filepath.FromSlash(key))
}
func (s ObjectStore) remove(ctx context.Context, provider, key, id string) error {
	if provider == "minio" {
		if s.client == nil {
			return ErrStorage
		}
		// Before named keys, object names were the immutable random ID. For
		// reusable keys only delete a file written by this particular upload.
		if path.Base(key) != id {
			info, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
			if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
				return nil
			}
			if err != nil {
				return err
			}
			if info.Metadata.Get("X-Amz-Meta-Zelior-Id") != id {
				return nil
			}
		}
		return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	err = root.Remove(filepath.FromSlash(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Staged uploads and committed deletions are retryable without keeping a
// database transaction open during object I/O. Cleanup records retain the unique upload ID.
func (m Content) CleanObjects(ctx context.Context) error {
	var jobs []struct{ ObjectKey, Provider, Path, Connection string }
	err := m.DB.WithContext(ctx).Raw(`UPDATE site_object_cleanup SET due_at=now()+interval '5 minutes'
 WHERE object_key IN (SELECT object_key FROM site_object_cleanup
   WHERE due_at<=now() AND NOT (provider='minio' AND connection='')
   ORDER BY due_at, object_key LIMIT 50 FOR UPDATE SKIP LOCKED)
 RETURNING object_key,provider,path,connection`).Scan(&jobs).Error
	if err != nil {
		return err
	}
	var failed bool
	for _, job := range jobs {
		backend, err := m.Storage.resolve(job.Connection)
		if err != nil || backend.remove(ctx, job.Provider, job.Path, job.ObjectKey) != nil {
			failed = true
			continue
		}
		if err := m.DB.WithContext(ctx).Exec("DELETE FROM site_object_cleanup WHERE object_key=?", job.ObjectKey).Error; err != nil {
			return err
		}
	}
	if failed {
		return ErrStorage
	}
	return nil
}
func (m Content) RunCleanup(ctx context.Context, report func(error)) {
	// Legacy jobs have no bucket identity. Never guess a bucket from a
	// current policy, or keep leasing jobs that cannot be completed.
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	var missing bool
	err := m.DB.WithContext(probe).Raw(`SELECT EXISTS (
		SELECT 1 FROM site_object_cleanup WHERE provider='minio' AND connection=''
	)`).Scan(&missing).Error
	stop()
	if ctx.Err() == nil {
		if err != nil {
			report(err)
		} else if missing {
			report(ErrS3Connection)
		}
	}
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			attempt, cancel := context.WithTimeout(ctx, 45*time.Second)
			err := m.CleanObjects(attempt)
			cancel()
			if err != nil && ctx.Err() == nil {
				report(err)
			}
		}
	}
}
