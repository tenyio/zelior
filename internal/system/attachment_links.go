package system

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

// Resolve only selected files, outside the library listing. A private bucket
// may allow the authenticated SDK to read an object that visitors cannot see.
func (m Content) AttachmentLinks(ctx context.Context, actor auth.Account, ids []int64) (map[int64]string, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, ErrContentInput
	}
	var rows []struct {
		ID, SizeBytes                                         int64
		Provider, Connection, Domain, PublicPath, StoragePath string
	}
	err := readAuthorized(m.DB, ctx, actor, AttachmentList, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT a.id,a.size_bytes,a.public_path,a.storage_path,p.provider,p.connection,p.options->>'domain' AS domain
   FROM site_attachment a JOIN storage_policy_config p ON p.id=a.policy_id WHERE NOT a.s3_detached AND a.id IN ?`, ids).Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	if len(rows) != len(ids) {
		return nil, ErrContentMissing
	}
	// Bound the total wait, even for a full page of attachments. No credentials
	// or redirects are used. Custom CDN addresses are never dialed by the server.
	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, 6)
	for i := range rows {
		row := &rows[i]
		if row.Provider != "minio" || row.Domain == "" {
			continue
		}
		conn, err := m.Storage.decode(row.Connection)
		if err != nil {
			row.Domain = ""
			continue
		}
		if !conn.directBucket(row.Domain) {
			continue
		}
		raw, err := url.PathUnescape(row.PublicPath)
		if err != nil || raw != "/"+row.StoragePath {
			row.Domain = ""
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if !m.Storage.anonymousObject(check, row.Domain+row.PublicPath, row.SizeBytes) {
				row.Domain = ""
			}
		})
	}
	wg.Wait()
	links := make(map[int64]string, len(rows))
	for _, row := range rows {
		links[row.ID] = row.Domain + row.PublicPath
		if row.Domain == "" && AccountPage(row.PublicPath) {
			links[row.ID] += "?attachment=1"
		}
	}
	return links, nil
}

func (c StorageConnection) directBucket(base string) bool {
	if !validEndpoint(c.Endpoint) {
		return false
	}
	if base == c.Endpoint+"/"+c.Bucket {
		return true
	}
	ep, _ := url.Parse(c.Endpoint)
	if base == ep.Scheme+"://"+c.Bucket+"."+ep.Host {
		return true
	}
	// Local development commonly mixes localhost and 127.0.0.1.
	u, err := url.Parse(base)
	local := func(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
	return err == nil && u.User == nil && u.Scheme == ep.Scheme && u.Port() == ep.Port() && local(u.Hostname()) && local(ep.Hostname()) && u.Path == "/"+c.Bucket && !strings.ContainsAny(base, "?#")
}

func (s ObjectStore) anonymousObject(ctx context.Context, address string, size int64) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil || s.transport == nil {
		return false
	}
	res, err := s.transport.RoundTrip(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK && res.ContentLength == size
}
