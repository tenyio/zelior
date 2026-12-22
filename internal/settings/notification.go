package settings

import "encoding/json"

type Lock int

const (
	Snapshot Lock = iota
	Shared
	Update
)

type Notification struct {
	Version         int64  `json:"version"`
	Enabled         bool   `json:"enabled"`
	ServerDefault   bool   `json:"server_default"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Mode            string `json:"mode"`
	From            string `json:"from"`
	Name            string `json:"name"`
	Username        string `json:"username"`
	Provider        string `json:"provider"`
	Region          string `json:"region"`
	AppID           string `json:"app_id"`
	Signature       string `json:"signature"`
	Template        string `json:"template"`
	International   bool   `json:"international"`
	GlobalSignature string `json:"global_signature"`
	GlobalTemplate  string `json:"global_template"`
	TTL             int64  `json:"ttl"`
	Length          int    `json:"length"`
	HasSecret       bool   `json:"has_secret"`
}

type channelRow struct {
	Settings, Credentials string
	Version               int64
}

// Notification returns the encrypted payload separately so it cannot be
// serialized as part of the channel settings. Management reads use Snapshot.
func (s Store) Notification(channel string, lock Lock) (Notification, string, error) {
	tx := s.tx
	// A joined SELECT that waits on a concurrent update can see the new
	// channel row but the old secret snapshot under READ COMMITTED. Acquire
	// the owner lock first, then read both rows in a fresh statement.
	if lock != Snapshot {
		q := "SELECT id FROM sys_config WHERE type='notification' AND key=?"
		switch lock {
		case Shared:
			q += " FOR SHARE"
		case Update:
			q += " FOR UPDATE"
		default:
			return Notification{}, "", ErrVersion
		}
		if err := affected(tx.Exec(q, channel)); err != nil {
			return Notification{}, "", err
		}
	}
	var row channelRow
	q := `SELECT c.value AS settings,coalesce(s.ciphertext,'') AS credentials,c.version
        FROM sys_config c LEFT JOIN sys_secret s ON s.name=c.secret_ref
        WHERE c.type='notification' AND c.key=?`
	if err := affected(tx.Raw(q, channel).Scan(&row)); err != nil {
		return Notification{}, "", err
	}
	n := Notification{Port: 465, Mode: "tls", Provider: "aliyun", Region: "cn-hangzhou", TTL: 300, Length: 6, ServerDefault: channel == "email"}
	if err := json.Unmarshal([]byte(row.Settings), &n); err != nil {
		return Notification{}, "", err
	}
	n.HasSecret = row.Credentials != ""
	n.Version = row.Version
	return n, row.Credentials, nil
}

func (s Store) SaveNotification(channel string, version int64, n Notification, ciphertext string) error {
	return s.save("notification", channel, version, struct {
		Notification
		Version   *int64 `json:"version,omitempty"`
		HasSecret *bool  `json:"has_secret,omitempty"`
	}{Notification: n}, ciphertext)
}
