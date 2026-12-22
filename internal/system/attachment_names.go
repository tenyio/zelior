package system

import (
	"crypto/rand"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	letters             = "abcdefghijklmnopqrstuvwxyz"
	digits              = "0123456789"
	defaultRandomLength = 6
)

var randomPlaceholder = regexp.MustCompile("^random-(alphabetic|num|alphanumeric):([1-9][0-9]{0,2})$")

func randomString(alphabet string, n int) string {
	// Reject the incomplete last group so each character is equally likely.
	buf := make([]byte, n)
	for i := 0; i < len(buf); {
		rand.Read(buf[i:])
		for _, b := range buf[i:] {
			if int(b) >= 256-256%len(alphabet) {
				continue
			}
			buf[i] = alphabet[int(b)%len(alphabet)]
			i++
		}
	}
	return string(buf)
}

func placeholder(key, stem string, now time.Time) (string, bool) {
	switch key {
	case "origin-filename":
		return stem, true
	case "uuid-with-dash":
		return uuid.NewString(), true
	case "uuid-no-dash":
		return strings.ReplaceAll(uuid.NewString(), "-", ""), true
	case "timestamp-sec":
		return strconv.FormatInt(now.Unix(), 10), true
	case "timestamp-ms":
		return strconv.FormatInt(now.UnixMilli(), 10), true
	case "year":
		return now.Format("2006"), true
	case "month":
		return now.Format("01"), true
	case "day":
		return now.Format("02"), true
	case "weekday":
		return strconv.Itoa((int(now.Weekday())+6)%7 + 1), true
	case "hour":
		return now.Format("15"), true
	case "minute":
		return now.Format("04"), true
	case "second":
		return now.Format("05"), true
	case "millisecond":
		return now.Format(".000")[1:], true
	}
	match := randomPlaceholder.FindStringSubmatch(key)
	if match == nil {
		return "", false
	}
	n, _ := strconv.Atoi(match[2])
	if n > 255 {
		return "", false
	}
	alphabet := letters + digits
	switch match[1] {
	case "alphabetic":
		alphabet = letters
	case "num":
		alphabet = digits
	}
	return randomString(alphabet, n), true
}

// Expand one pass only. A filename that contains template syntax is literal data.
func expandName(pattern, stem string, now time.Time) (string, bool) {
	var out strings.Builder
	for {
		before, tail, found := strings.Cut(pattern, "${")
		out.WriteString(before)
		if !found {
			break
		}
		key, rest, closed := strings.Cut(tail, "}")
		if !closed {
			return "", false
		}
		value, ok := placeholder(key, stem, now)
		if !ok {
			return "", false
		}
		out.WriteString(value)
		if out.Len() > 255*4 {
			return "", false
		}
		pattern = rest
	}
	result := strings.TrimSpace(out.String())
	return result, fileNameOK(result)
}

// A leading slash is relative to the policy's root, never a filesystem root.
func normalizeDirectory(pattern string) string {
	pattern = strings.Trim(strings.TrimSpace(pattern), "/")
	if pattern == "" {
		return "/"
	}
	return pattern
}

var directorySegment = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

func uploadDirectory(pattern string, now time.Time) (string, error) {
	if pattern == "/" {
		return "", nil
	}
	if pattern == "" || len(pattern) > 128 || strings.Contains(pattern, "${origin-filename}") {
		return "", ErrUploadDirectory
	}
	parts := strings.Split(pattern, "/")
	for i, part := range parts {
		if strings.TrimSpace(part) != part {
			return "", ErrUploadDirectory
		}
		resolved, ok := expandName(part, "", now)
		if !ok || !directorySegment.MatchString(resolved) {
			return "", ErrUploadDirectory
		}
		parts[i] = resolved
	}
	directory := strings.Join(parts, "/")
	if reservedDirectory(parts[0]) {
		return "", ErrAttachmentPath
	}
	// Leave room for the separator and the random object key within S3's 1024 bytes.
	if len(directory) > 1024-1-26 {
		return "", ErrUploadDirectory
	}
	return directory, nil
}

func (p PolicyOptions) validNaming() bool {
	if !slices.Contains([]string{"", "keep", "suffix", "alphanumeric", "alphabetic", "reject"}, p.Duplicate) {
		return false
	}
	switch p.Rename {
	case "", "keep", "uuid", "timestamp-ms", "random", "timestamp":
		return true
	case "origin-random", "date-random", "datetime-random", "alphabetic":
		return p.RandomLength >= 0 && p.RandomLength <= 128
	case "custom":
		if !validText(p.Template, 512) {
			return false
		}
		_, ok := expandName(p.Template, "x", time.Now())
		return ok
	}
	return false
}

func withSuffix(base, suffix, ext string) string {
	limit := 255 - utf8.RuneCountInString(suffix+ext)
	if utf8.RuneCountInString(base) > limit {
		base = string([]rune(base)[:limit])
	}
	return base + suffix + ext
}

func (p PolicyOptions) renamed(name, ext string, now time.Time) (string, error) {
	stem := strings.TrimSuffix(name, ext)
	n := p.RandomLength
	if n == 0 {
		n = defaultRandomLength
	}
	if n < 1 || n > 128 {
		return "", ErrContentInput
	}
	switch p.Rename {
	case "", "keep":
		return name, nil
	case "uuid":
		return uuid.NewString() + ext, nil
	case "timestamp-ms":
		return strconv.FormatInt(now.UnixMilli(), 10) + ext, nil
	case "origin-random":
		return withSuffix(stem, "-"+randomString(letters, n), ext), nil
	case "date-random":
		return now.Format("2006-01-02-") + randomString(letters, n) + ext, nil
	case "datetime-random":
		return now.Format("2006-01-02T15:04:05-") + randomString(letters, n) + ext, nil
	case "alphabetic":
		return randomString(letters, n) + ext, nil
	case "custom":
		base, ok := expandName(p.Template, stem, now)
		if !ok || !fileNameOK(base+ext) {
			return "", ErrContentInput
		}
		return base + ext, nil
	// Preserve previously saved formats.
	case "random":
		return rand.Text() + ext, nil
	case "timestamp":
		return now.UTC().Format("20060102-150405.000") + ext, nil
	}
	return "", ErrContentInput
}

// Keep application endpoints and static resources outside the attachment namespace.
func reservedDirectory(first string) bool {
	switch first {
	case "api", "health", "oauth", "open", "swagger", ".well-known", "assets", "src", "node_modules", "settings":
		return true
	}
	return false
}

// AccountPage reports exact SPA routes that could also name files uploaded
// before the console and personal pages moved into their own namespaces.
func AccountPage(raw string) bool {
	switch raw {
	case "/console", "/uc", "/uc/notifications", "/uc/devices", "/uc/messages",
		"/console/attachments", "/console/s3-associations", "/console/site-menus", "/console/theme", "/console/icons",
		"/console/users", "/console/roles", "/console/system-settings", "/console/parameters", "/console/dict-types",
		"/console/operation-logs", "/console/login-logs", "/console/monitor", "/console/jobs", "/console/open-applications":
		return true
	}
	return false
}

// PublicAttachmentPath reserves page URLs for new uploads and imports.
func PublicAttachmentPath(raw string) string {
	if AccountPage(raw) {
		return ""
	}
	return ExistingAttachmentPath(raw)
}

// ExistingAttachmentPath accepts a decoded request path. Escape the filename once,
// including literal percent signs, so lookup and copied URLs use the same spelling.
func ExistingAttachmentPath(raw string) string {
	if !strings.HasPrefix(raw, "/") || len(raw) > 2048 {
		return ""
	}
	relative := strings.TrimPrefix(raw, "/")
	dir, leaf := path.Split(relative)
	if !fileNameOK(leaf) || strings.HasPrefix(relative, "@") || strings.HasPrefix(relative, ".") {
		return ""
	}
	if dir == "" {
		if reservedDirectory(leaf) {
			return ""
		}
		switch leaf {
		case "index.html", "home-extension.html", "vite.svg", "favicon.ico", "robots.txt", "setup", "login", "register":
			return ""
		}
	} else {
		parts := strings.Split(strings.TrimSuffix(dir, "/"), "/")
		if reservedDirectory(parts[0]) {
			return ""
		}
		for _, part := range parts {
			if !directorySegment.MatchString(part) {
				return ""
			}
		}
	}
	return "/" + dir + url.PathEscape(leaf)
}

type attachmentLocation struct {
	name, publicPath, objectPath string
}

func attachmentPathTaken(tx *gorm.DB, public, key string) (bool, error) {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", public).Error; err != nil {
		return false, err
	}
	var exists bool
	err := tx.Raw("SELECT EXISTS(SELECT 1 FROM site_attachment WHERE public_path=?) OR EXISTS(SELECT 1 FROM site_object_cleanup WHERE provider='minio' AND path=?)", public, key).Row().Scan(&exists)
	return exists, err
}

// Reserve a URL across policies, including S3 transfers that have not committed
// yet. Storage operations run outside this short transaction.
func (p PolicyOptions) location(tx *gorm.DB, directory, original string, now time.Time) (attachmentLocation, error) {
	ext := path.Ext(original)
	if len(ext) > 32 || ext == original {
		ext = ""
	}
	name, err := p.renamed(original, ext, now)
	if err != nil {
		return attachmentLocation{}, err
	}
	base := strings.TrimSuffix(name, ext)
	leaf := name
	for range 8 {
		key := path.Join(directory, leaf)
		public := PublicAttachmentPath("/" + key)
		// Keep the escaped value within the PostgreSQL unique index entry limit.
		if public == "" || len(key) > 1024 || len(public) > 2600 {
			return attachmentLocation{}, ErrAttachmentPath
		}
		exists, err := attachmentPathTaken(tx, public, key)
		if err != nil {
			return attachmentLocation{}, err
		}
		if !exists {
			return attachmentLocation{name: name, publicPath: public, objectPath: key}, nil
		}
		var suffix string
		switch p.Duplicate {
		case "", "keep", "suffix":
			suffix = "-" + rand.Text()[:8]
		case "alphanumeric":
			suffix = "_" + randomString(letters+digits, 4)
		case "alphabetic":
			suffix = "_" + randomString(letters, 4)
		default:
			return attachmentLocation{}, ErrDuplicateFile
		}
		leaf = withSuffix(base, suffix, ext)
		if p.Duplicate != "" && p.Duplicate != "keep" {
			name = leaf
		}
	}
	return attachmentLocation{}, ErrDuplicateFile
}
