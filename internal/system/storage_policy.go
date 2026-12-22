package system

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/settings"
)

var (
	ErrPolicyLimit       = errors.New("upload exceeds policy limit")
	ErrPolicyMedia       = errors.New("unsupported upload category")
	ErrEndpoint          = errors.New("invalid storage endpoint")
	ErrPublicBase        = errors.New("invalid public attachment base URL")
	ErrAttachmentPath    = errors.New("reserved or invalid public attachment path")
	ErrUploadDirectory   = errors.New("invalid upload directory")
	ErrS3Connection      = errors.New("S3 connection required")
	ErrStorageKey        = errors.New("storage key unavailable")
	ErrPolicyRecovery    = errors.New("cannot confirm original storage location")
	ErrPolicyCredentials = errors.New("both S3 credentials are required")
	ErrDuplicateFile     = errors.New("duplicate file")
)

type PolicyOptions struct {
	Hidden       bool        `json:"hidden"`
	Priority     int         `json:"priority"`
	Template     string      `json:"template,omitempty"`
	RandomLength int         `json:"random_length,omitempty"`
	Rename       string      `json:"rename"`
	Duplicate    string      `json:"duplicate"`
	Domain       string      `json:"domain"`
	Suffixes     []URLSuffix `json:"suffixes"`
	Thumbnail    string      `json:"thumbnail"`
}
type URLSuffix struct {
	Extensions string `json:"extensions"`
	Query      string `json:"query"`
}
type StorageConnection struct {
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	Style     string `json:"style"`
	Region    string `json:"region"`
	Agent     string `json:"agent"`
	AccessKey string `json:"access_key,omitempty"`
	SecretKey string `json:"secret_key,omitempty"`
}

const storageContext = "zelior/storage/v1"

func validEndpoint(origin string) bool {
	if !validOrigin(origin) {
		return false
	}
	u, _ := url.Parse(origin)
	if strings.HasSuffix(u.Host, ":") || strings.Contains(u.Host, "%") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil {
		return storageAddress(ip)
	}
	return true
}
func validOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && validText(origin, 512) && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && origin == u.Scheme+"://"+u.Host
}
func (s ObjectStore) decode(raw string) (StorageConnection, error) {
	var conn StorageConnection
	err := s.policies.open(storageContext, raw, &conn)
	return conn, err
}
func (s ObjectStore) resolve(raw string) (ObjectStore, error) {
	if raw == "" {
		return s, nil
	}
	c, err := s.decode(raw)
	if err != nil {
		return s, err
	}
	return s.connect(c)
}

func (s ObjectStore) connect(c StorageConnection) (ObjectStore, error) {
	if !validEndpoint(c.Endpoint) {
		return s, ErrEndpoint
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return s, ErrEndpoint
	}
	style := minio.BucketLookupPath
	if c.Style == "virtual" {
		style = minio.BucketLookupDNS
	}
	s.client, err = minio.New(u.Host, &minio.Options{Secure: u.Scheme == "https", Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Region: c.Region, BucketLookup: style, Transport: s.transport})
	if err != nil {
		return s, ErrStorage
	}
	if c.Agent != "" {
		name, version, _ := strings.Cut(c.Agent, "/")
		s.client.SetAppInfo(name, version)
	}
	s.bucket = c.Bucket
	return s, nil
}

var bucketName = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")
var agentName = regexp.MustCompile("^[a-zA-Z0-9._-]+/[a-zA-Z0-9._-]+$")
var regionName = regexp.MustCompile("^[a-zA-Z0-9_-]{0,64}$")

func (c StorageConnection) sameLocation(other StorageConnection) bool {
	return c.Endpoint == other.Endpoint && c.Bucket == other.Bucket && c.Style == other.Style
}
func (c *StorageConnection) normalizeEndpoint() {
	if c != nil {
		c.Endpoint = strings.TrimSuffix(strings.TrimSpace(c.Endpoint), "/")
	}
}
func (c *StorageConnection) suppliedKeys() bool {
	return c != nil && (c.AccessKey != "" || c.SecretKey != "")
}

func (s ObjectStore) connectionDetails(next *StorageConnection, old string, used bool) (StorageConnection, error) {
	if next == nil && old != "" {
		return s.decode(old)
	}
	if next == nil || next.Endpoint == "" {
		return StorageConnection{}, ErrS3Connection
	}
	if next.suppliedKeys() && (next.AccessKey == "" || next.SecretKey == "") {
		return StorageConnection{}, ErrPolicyCredentials
	}
	if !validEndpoint(next.Endpoint) {
		return StorageConnection{}, ErrEndpoint
	}
	c := *next
	if !bucketName.MatchString(c.Bucket) || strings.Contains(c.Bucket, "..") || !regionName.MatchString(c.Region) || (c.Style != "path" && c.Style != "virtual") || c.Agent != "" && (len(c.Agent) > 120 || !agentName.MatchString(c.Agent)) {
		return StorageConnection{}, ErrContentInput
	}
	previous, err := s.decode(old)
	if err != nil {
		return StorageConnection{}, err
	}
	if used && old != "" && !c.sameLocation(previous) {
		return StorageConnection{}, ErrContentUsed
	}
	if c.AccessKey == "" && c.SecretKey == "" && c.sameLocation(previous) {
		c.AccessKey, c.SecretKey = previous.AccessKey, previous.SecretKey
	}
	if !validText(c.AccessKey, 256) || !validText(c.SecretKey, 512) {
		return StorageConnection{}, ErrContentInput
	}
	return c, nil
}

func (s ObjectStore) connection(next *StorageConnection, old string, used bool) (string, error) {
	if next == nil && old != "" {
		return old, nil
	}
	c, err := s.connectionDetails(next, old, used)
	if err != nil {
		return "", err
	}
	return s.policies.seal(storageContext, c)
}

type ProbeInput struct {
	ID         int64              `json:"id,string"`
	Version    int64              `json:"version"`
	Connection *StorageConnection `json:"connection"`
}

func (m Content) Probe(ctx context.Context, a auth.Account, in ProbeInput) error {
	var stored string
	err := readAuthorized(m.DB, ctx, a, AttachmentPolicyManage, func(tx *gorm.DB) error {
		if in.ID == 0 {
			return nil
		}
		// Explicit credentials are independent of the saved encryption key.
		// Keep the version and provider check even when no secret is reused.
		if in.Connection.suppliedKeys() {
			return affected(tx.Raw("SELECT id FROM site_storage_policy WHERE id=? AND version=? AND provider='minio'", in.ID, in.Version).Scan(new(int64)))
		}
		return affected(tx.Raw("SELECT connection FROM storage_policy_config WHERE id=? AND version=? AND provider='minio'", in.ID, in.Version).Scan(&stored))
	})
	if err != nil {
		return err
	}
	in.Connection.normalizeEndpoint()
	details, err := m.Storage.connectionDetails(in.Connection, stored, false)
	if err != nil {
		return err
	}
	store, err := m.Storage.connect(details)
	if err != nil {
		return err
	}
	return store.checkBucket(ctx)
}

func (store ObjectStore) checkBucket(ctx context.Context) error {
	check, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	ok, err := store.client.BucketExists(check, store.bucket)
	if err != nil || !ok {
		return ErrStorage
	}
	return nil
}

var extensions = regexp.MustCompile("^[A-Za-z0-9]+(,[A-Za-z0-9]+)*$")

func validSuffix(s string) bool {
	return strings.HasPrefix(s, "?") && validText(s, 512) && !strings.ContainsAny(s, " #<>\"")
}

// A CDN may expose a bucket under a path. This is independent of the
// S3 endpoint, which must remain a bare origin.
func validPublicBase(base string) bool {
	u, err := url.Parse(base)
	if err != nil || !validText(base, 512) || !validOrigin(u.Scheme+"://"+u.Host) ||
		u.User != nil || strings.ContainsAny(base, " ?#\\<>\"") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, "\\\r\n\x00") {
			return false
		}
	}
	return true
}

func (p PolicyOptions) valid() bool {
	if p.Priority < -1000000 || p.Priority > 1000000 || len(p.Suffixes) > 20 {
		return false
	}
	for _, suffix := range p.Suffixes {
		if len(suffix.Extensions) > 256 || !extensions.MatchString(suffix.Extensions) || !validSuffix(suffix.Query) {
			return false
		}
	}
	return (p.Thumbnail == "" || validSuffix(p.Thumbnail) && strings.Contains(p.Thumbnail, "{width}")) &&
		p.validNaming()
}

func (m Content) savePolicy(tx *gorm.DB, id int64, in FolderInput, recovery *policyRecovery) (int64, error) {
	in.Connection.normalizeEndpoint()
	var row AttachmentFolder
	if id != 0 {
		if err := affected(tx.Raw("SELECT * FROM storage_policy_config WHERE id=? AND version=? FOR UPDATE", id, in.Version).Scan(&row)); err != nil {
			return 0, err
		}
		if recovery != nil {
			if err := recovery.recheck(tx, row); err != nil {
				return 0, err
			}
			// Only this request's freshly verified credentials may replace the unreadable pair.
			row.Connection = ""
		}
		if in.Provider != "" && in.Provider != row.Provider {
			return 0, ErrContentInput
		}
		in.Provider = row.Provider
		if in.Prefix == "" {
			in.Prefix = row.Prefix
		}
	}
	in.Prefix = normalizeDirectory(in.Prefix)
	if _, err := uploadDirectory(in.Prefix, time.Now()); err != nil {
		return 0, err
	}
	if in.Provider != "local" && in.Provider != "minio" {
		return 0, ErrContentInput
	}
	if in.Options != nil {
		row.Options = *in.Options
	}
	row.Options.Domain = strings.TrimRight(strings.TrimSpace(row.Options.Domain), "/")
	if row.Options.Domain != "" && !validPublicBase(row.Options.Domain) {
		return 0, ErrPublicBase
	}
	if !row.Options.valid() || in.Provider == "local" && in.Connection != nil {
		return 0, ErrContentInput
	}
	var used bool
	if id != 0 {
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM site_attachment WHERE policy_id=?)", id).Row().Scan(&used); err != nil {
			return 0, err
		}
		// The policy editor resubmits the connection even for unrelated changes.
		moved := false
		if next := in.Connection; next != nil {
			previous, err := m.Storage.decode(row.Connection)
			if err != nil {
				return 0, err
			}
			moved = row.Connection != "" && !next.sameLocation(previous)
		}
		if row.Options.Hidden || moved {
			if err := checkDefault(tx, true, id); err != nil {
				return 0, err
			}
		}
	}
	var encoded string
	if in.Provider == "minio" {
		var err error
		encoded, err = m.Storage.connection(in.Connection, row.Connection, used)
		if err != nil {
			return 0, err
		}
	}
	raw, err := json.Marshal(row.Options)
	if err != nil {
		return 0, err
	}
	if id == 0 {
		err = tx.Raw("INSERT INTO site_storage_policy(name,provider,prefix,options) VALUES(?,?,?,?::jsonb) RETURNING id", in.Name, in.Provider, in.Prefix, string(raw)).Row().Scan(&id)
	} else {
		err = affected(tx.Exec("UPDATE site_storage_policy SET name=?,prefix=?,options=?::jsonb,version=version+1 WHERE id=? AND version=?", in.Name, in.Prefix, string(raw), id, in.Version))
	}
	if err != nil || encoded == "" {
		return id, err
	}
	ref, err := settings.In(tx).SavePolicySecret(id, encoded)
	if err != nil {
		return 0, err
	}
	return id, tx.Exec("UPDATE site_storage_policy SET secret_ref=? WHERE id=? AND secret_ref IS DISTINCT FROM ?", ref, id, ref).Error
}
