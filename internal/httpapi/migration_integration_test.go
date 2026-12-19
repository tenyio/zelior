package httpapi

import (
	"strings"
	"testing"
	"zelior/migrations"
)

// Exercise the published 1.0.0 baseline with data, including a failed
// retirement of the legacy authorization table and a subsequent retry.
func TestMigrationUpgrade(t *testing.T) {
	db, p := migrationFixture(t)
	ctx := t.Context()
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	up := func(version int64) {
		t.Helper()
		if _, err := p.UpTo(ctx, version); err != nil {
			t.Fatal(err)
		}
	}
	up(33)
	exec("INSERT INTO sys_user (username, display_name, password_hash) VALUES ('upgrade', 'Upgrade', 'unused')")
	exec("UPDATE sys_parameter SET value='Upgrade' WHERE key='ui.app_name'")
	exec("INSERT INTO sys_user (username,display_name,password_hash,activation_code_hash,activation_expires_at) VALUES ('pending','Pending','obsolete','old-code',now()+interval '1 hour')")
	up(36)
	exec("INSERT INTO open_application(name) VALUES ('Upgrade')")
	exec(`INSERT INTO open_client(application_id,client_id,kind,name,redirect_uris,origins,scopes,dictionaries,secret_digest)
 SELECT id,'upgrade','SPA','Example','[]','[]','[]','[]','' FROM open_application`)
	exec(`INSERT INTO open_auth_code(digest,client_id,user_id,session_version,client_version,redirect_uri,scopes,nonce,challenge,expires_at)
 SELECT 'fixture',c.id,u.id,1,1,'','','','',now()+interval '1 hour' FROM open_client c CROSS JOIN sys_user u WHERE u.username='upgrade'`)
	if _, err := p.Up(ctx); err == nil || !strings.Contains(err.Error(), "legacy authorization codes are still active") {
		t.Fatalf("expected active-code guard, got %v", err)
	}
	if v, _, err := p.GetVersions(ctx); err != nil || v != 36 {
		t.Fatalf("unexpected version after failure: %d %v", v, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM open_auth_code").Scan(&count); err != nil || count != 1 {
		t.Fatalf("code lost: %d %v", count, err)
	}
	exec("UPDATE open_auth_code SET expires_at=now()-interval '1 minute'")
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if err := migrations.CheckApplied(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if applied, err := p.Up(ctx); err != nil || len(applied) != 0 {
		t.Fatalf("unexpected repeat: %v %v", applied, err)
	}
	var ok bool
	err := db.QueryRowContext(ctx, `SELECT to_regclass('open_auth_code') IS NULL
 AND to_regclass('sys_business_cache_pending') IS NULL
 AND EXISTS (SELECT 1 FROM sys_user WHERE username='upgrade' AND NOT email_verified AND password_hash='unused' AND session_version=1)
 AND NOT EXISTS (SELECT 1 FROM sys_parameter WHERE key='sys.init.password')
 AND EXISTS (SELECT 1 FROM sys_user WHERE username='pending' AND activation_code_hash='revoked' AND activation_expires_at IS NULL AND password_hash='' AND session_version=2)
 AND EXISTS (SELECT 1 FROM sys_parameter WHERE key='sys.user.register.enabled' AND value='false')
 AND EXISTS (SELECT 1 FROM sys_parameter WHERE key='ui.app_name' AND value='Upgrade')
 AND EXISTS (SELECT 1 FROM open_client WHERE client_id='upgrade')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("upgrade postconditions failed: %v", err)
	}
}
