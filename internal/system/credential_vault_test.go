package system

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestNotifierCredentialKeys(t *testing.T) {
	app := bytes.Repeat([]byte{1}, 32)
	var u Users
	if err := u.Storage.ConfigureCredentials(app[:31]); !errors.Is(err, ErrStorageKey) || u.Storage.notifications.available() || u.Storage.policies.available() {
		t.Fatal("accepted short application secret")
	}
	if err := u.Storage.ConfigureCredentials(app); err != nil {
		t.Fatal(err)
	}
	want := channelKeys{"test-id", "test-secret"}
	const aad = "zelior/notifier/v1/sms"
	raw, err := u.Storage.notifications.seal(aad, want)
	if err != nil || !strings.HasPrefix(raw, derivedPrefix) {
		t.Fatal("notification encryption", err)
	}
	if _, err = u.openCredentials("email", raw); !errors.Is(err, ErrStorageKey) {
		t.Fatal("wrong channel accepted")
	}
	if err = u.Storage.policies.open(aad, raw, &channelKeys{}); !errors.Is(err, ErrStorageKey) {
		t.Fatal("derived S3 key opened a notification")
	}
	var restarted Users
	if err = restarted.Storage.ConfigureCredentials(app); err != nil {
		t.Fatal(err)
	}
	if got, err := restarted.openCredentials("sms", raw); err != nil || got != want {
		t.Fatal("could not read saved credentials after restart")
	}
	for _, record := range []string{strings.TrimPrefix(raw, derivedPrefix), derivedPrefix + "invalid"} {
		if _, err := restarted.openCredentials("sms", record); !errors.Is(err, ErrStorageKey) {
			t.Fatal("accepted unversioned or malformed credentials")
		}
	}
	if err = restarted.Storage.ConfigureCredentials(bytes.Repeat([]byte{2}, 32)); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.openCredentials("sms", raw); !errors.Is(err, ErrStorageKey) {
		t.Fatal("accepted credentials encrypted with a different application secret")
	}
}
