package system

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestNotifierCredentialKeys(t *testing.T) {
	app := bytes.Repeat([]byte{1}, 32)
	dedicated := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32))
	var u Users
	if err := u.Storage.ConfigurePolicies("", app); err != nil {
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
	if err = u.Storage.ConfigurePolicies(dedicated, app); err != nil {
		t.Fatal(err)
	}
	if got, err := u.openCredentials("sms", raw); err != nil || got != want {
		t.Fatal("could not read derived record with dedicated key configured")
	}
	legacy, err := u.Storage.notifications.seal(aad, want)
	if err != nil || strings.HasPrefix(legacy, derivedPrefix) {
		t.Fatal("expected dedicated key")
	}
	if err = u.Storage.ConfigurePolicies(dedicated, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := u.openCredentials("sms", legacy); err != nil || got != want {
		t.Fatal("dedicated record requires application secret")
	}
	if err = u.Storage.ConfigurePolicies("", bytes.Repeat([]byte{2}, 32)); err != nil {
		t.Fatal(err)
	}
	for _, record := range []string{raw, legacy, derivedPrefix + "invalid"} {
		if _, err := u.openCredentials("sms", record); !errors.Is(err, ErrStorageKey) {
			t.Fatal("unreadable record did not fail closed")
		}
	}
}
