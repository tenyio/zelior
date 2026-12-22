package httpapi

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pressly/goose/v3"
	"zelior/migrations"
)

// The development baselines 43–58 were deployed before the next Git
// snapshot. Reconstruct each once, checking its exact historical digest.
func developmentBaselines(t *testing.T) map[int64]fstest.MapFS {
	t.Helper()
	data, err := exec.Command("git", "show", "dc1c40a1da12a4a4dd1ca7c34126d618d2f979cf:migrations/00059_baseline.sql").Output()
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != "5a3b0a22d8d41b3ff382bce971852d9b0b564212c6b0955f81d32002b2ba0027" {
		t.Fatal("historical 00059 checksum mismatch")
	}
	history := map[int64]fstest.MapFS{59: {"00059_baseline.sql": &fstest.MapFile{Data: data}}}
	sql := strings.ReplaceAll(string(data), "\r\n", "\n")
	_, down, _ := strings.Cut(sql, "-- +goose Down")
	prior58, _, _ := strings.Cut(sql, "-- S3 visibility is independent")
	sql = strings.NewReplacer("33 AND 58", "33 AND 57", "56,57,58)", "56,57)").Replace(prior58) + "-- +goose Down" + down
	if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "8a86b7696881b6cc88a3aa927381834a8285b5af49cb6f4439abb9368be5e9e5" {
		t.Fatal("historical 00058 checksum mismatch")
	}
	history[58] = fstest.MapFS{"00058_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	{
		prior57, _, _ := strings.Cut(sql, "-- Preserve existing links and expand")
		sql = strings.NewReplacer("33 AND 57", "33 AND 56", "55,56,57)", "55,56)").Replace(prior57) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "824f21743867918dde3d613b82f3eec5b9ff74bc6ea7ba4ac8e6c8331e865e4d" {
			t.Fatal("historical 00057 checksum mismatch")
		}
		history[57] = fstest.MapFS{"00057_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior56, _, _ := strings.Cut(sql, "-- Keep legacy link URLs unchanged.")
		sql = strings.NewReplacer("33 AND 56", "33 AND 55", "54,55,56)", "54,55)", "version_id IN (55,56)", "version_id=55").Replace(prior56) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "b32c79d1e782807b0f88f950df7fc90d2bfa21be048e5e6ef909e6ad28570686" {
			t.Fatal("historical 00056 checksum mismatch")
		}
		history[56] = fstest.MapFS{"00056_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior55, _, _ := strings.Cut(sql, "END IF;\nEND;\n$avatar$;")
		sql = strings.NewReplacer("33 AND 55", "33 AND 54", "53,54,55)", "53,54)", "version_id IN (54,55)", "version_id=54", "-- +goose StatementBegin\nDO $avatar$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=55) THEN\n", "").Replace(prior55) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "c66e3ac8fe5de6d3867ef24fe5e9d31863a69a4a355af86a39c005de19d46371" {
			t.Fatal("historical 00055 checksum mismatch")
		}
		history[55] = fstest.MapFS{"00055_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior54, _, _ := strings.Cut(sql, "END IF;\nEND;\n$personal$;")
		sql = strings.NewReplacer("33 AND 54", "33 AND 53", "51,52,53,54)", "51,52,53)", "version_id IN (52,53,54)", "version_id IN (52,53)", "version_id IN (53,54)", "version_id=53", "-- +goose StatementBegin\nDO $personal$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=54) THEN\n", "").Replace(prior54) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "95d4b879efcd9c1f5422d9d704feab958b22e0244fa41b3946db28aed1922acd" {
			t.Fatal("historical 00054 checksum mismatch")
		}
		history[54] = fstest.MapFS{"00054_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior53, _, _ := strings.Cut(sql, "END IF;\nEND;\n$messages$;")
		sql = strings.NewReplacer("33 AND 53", "33 AND 52", "51,52,53)", "51,52)", "version_id IN (52,53)", "version_id=52", "-- +goose StatementBegin\nDO $messages$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=53) THEN\n", "").Replace(prior53) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "25207dce48c053bdfa9f33764d4a27c7f2da470236a9a8fd34be9eeba1fff1ec" {
			t.Fatal("historical 00053 checksum mismatch")
		}
		history[53] = fstest.MapFS{"00053_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior52, _, _ := strings.Cut(sql, "END IF;\nEND;\n$storage_paths$;")
		sql = strings.NewReplacer("33 AND 52", "33 AND 51", "50,51,52)", "50,51)", "version_id IN (51,52)", "version_id=51", "-- +goose StatementBegin\nDO $storage_paths$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=52) THEN\n", "").Replace(prior52) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "0dd703e9a8a182dbbcd6e525300ddccd6385742f1070d83b46c348dda762e82c" {
			t.Fatal("historical 00052 checksum mismatch")
		}
		history[52] = fstest.MapFS{"00052_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior51, _, _ := strings.Cut(sql, "END IF;\nEND;\n$public_paths$;")
		sql = strings.NewReplacer("33 AND 51", "33 AND 50", "49,50,51)) THEN", "49,50)) THEN", "version_id IN (50,51)", "version_id=50", "-- +goose StatementBegin\nDO $public_paths$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=51) THEN\n", "").Replace(prior51) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "ad32100c34b8996ad19bb56cf84a0f488ad11efa3e6640f7cc320193fc4818be" {
			t.Fatal("historical 00051 checksum mismatch")
		}
		history[51] = fstest.MapFS{"00051_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		base, _, _ := strings.Cut(sql, "WHERE NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=50);")
		sql = strings.NewReplacer("33 AND 50", "33 AND 49", "version_id IN (46,47,48,49,50)", "version_id IN (46,47,48,49)", "version_id IN (48,49,50)", "version_id IN (48,49)", "version_id IN (49,50)", "version_id=49", "SELECT 'sys.user.recover.sms.enabled'", "VALUES\n    ('sys.user.recover.sms.enabled'").Replace(strings.TrimSuffix(base, "\n")) + ");\n\n-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "c6d1d20e07dbbc5a47a80536db1d71a7ed2cbce0c4150716749033562d1177bd" {
			t.Fatal("historical 00050 checksum mismatch")
		}
		history[50] = fstest.MapFS{"00050_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		prior, _, _ := strings.Cut(sql, "END IF;\nEND;\n$sms_accounts$;")
		sql = strings.NewReplacer("('本地存储','local','uploads');", "('本地存储','local','uploads'),('MinIO','minio','zelior');", "33 AND 49", "33 AND 48", "version_id IN (46,47,48,49)", "version_id IN (46,47,48)", "version_id IN (48,49)", "version_id=48", "-- +goose StatementBegin\nDO $sms_accounts$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=49) THEN\n", "").Replace(prior) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "d711cf9fc8f52af4fc0dcfbaf4346d5303b983658f54b6bcf2fe50a2d775a063" {
			t.Fatal("historical 00049 checksum mismatch")
		}
		history[49] = fstest.MapFS{"00049_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		legacy, _, _ := strings.Cut(sql, "END IF;\nEND;\n$uploads$;")
		sql = strings.NewReplacer("33 AND 48", "33 AND 47", "version_id IN (46,47,48)", "version_id IN (46,47)", "-- +goose StatementBegin\nDO $uploads$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=48) THEN\n", "").Replace(legacy) + "-- +goose Down" + down
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "da49dc53a8057f75121c1218271e1bb76a12de66fc591d976d7346a8bac045af" {
			t.Fatal("historical 00048 checksum mismatch")
		}
		history[48] = fstest.MapFS{"00048_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		first, _, _ := strings.Cut(sql, "CREATE TABLE site_upload_defaults")
		_, rest, _ := strings.Cut(sql, "-- +goose Down")
		sql = strings.NewReplacer("33 AND 47", "33 AND 46", "version_id IN (46,47)", "version_id=46", "ADD COLUMN IF NOT EXISTS options", "ADD COLUMN options", "ADD COLUMN IF NOT EXISTS connection", "ADD COLUMN connection").Replace(first) + "-- +goose Down" + rest
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "eeb919b736984908a3f4ffa8db2b0c5a684c8ceb75506155f8663fc1cc9f38b6" {
			t.Fatal("historical 00047 checksum mismatch")
		}
		history[47] = fstest.MapFS{"00047_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		sql = strings.Replace(sql, "33 AND 46", "33 AND 45", 1)
		sql = strings.Replace(sql, "-- +goose StatementBegin\nDO $content$\nBEGIN\nIF NOT EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied AND version_id=46) THEN\n", "", 1)
		sql = strings.Replace(sql, "END IF;\nEND;\n$content$;\n-- +goose StatementEnd\n\nALTER TABLE site_storage_policy ADD COLUMN options jsonb NOT NULL DEFAULT '{}',\n    ADD COLUMN connection text NOT NULL DEFAULT '';\nALTER TABLE site_object_cleanup ADD COLUMN connection text NOT NULL DEFAULT '';\n\n", "", 1)
		if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "1ed12a3623a1767422d3454e3167c3e87c8faad3954ea6c2849c5e77757dd2d6" {
			t.Fatal("historical 00046 checksum mismatch")
		}
		history[46] = fstest.MapFS{"00046_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		before, _, ok := strings.Cut(sql, "CREATE TABLE site_menu (")
		_, after, found := strings.Cut(sql, "-- +goose Down")
		sql = strings.NewReplacer("33 AND 45", "33 AND 44", "prior_version >= 44", "prior_version = 44", "CREATE TABLE IF NOT EXISTS sys_workspace_layout", "CREATE TABLE sys_workspace_layout").Replace(before) + "-- +goose Down" + after
		if !ok || !found || fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "e5a4124f1e893c583d872bbbb29ef5873523685d8cd61b7b1731db6b5842547f" {
			t.Fatal("historical 00045 checksum mismatch")
		}
		history[45] = fstest.MapFS{"00045_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		before, _, ok := strings.Cut(sql, "CREATE TABLE sys_workspace_layout (")
		_, after, found := strings.Cut(sql, "-- +goose Down")
		sql = strings.Replace(before, "33 AND 44", "33 AND 43", 1) + "-- +goose Down" + after
		sql = strings.Replace(sql, "    IF prior_version = 44 THEN\n        RETURN;\n    END IF;\n\n", "", 1)
		if !ok || !found || fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != "0f51e885570cad93157414618e7945af0f77509a84e38d47ee5067b6b0f954be" {
			t.Fatal("historical 00044 checksum mismatch")
		}
		history[44] = fstest.MapFS{"00044_baseline.sql": &fstest.MapFile{Data: []byte(sql)}}
	}
	{
		before, _, ok := strings.Cut(sql, "    -- Update only the original seed")
		_, after, found := strings.Cut(sql, "    CREATE TABLE sys_role_permission (")
		data = []byte(strings.Replace(before, "33 AND 43", "33 AND 42", 1) + "    CREATE TABLE sys_role_permission (" + after)
		if !ok || !found || fmt.Sprintf("%x", sha256.Sum256(data)) != "e6aa087d6703404fe4beb94b083db25bbbcb3fecb3d0c5cf67862cc8931c4685" {
			t.Fatal("historical 00043 checksum mismatch")
		}
		history[43] = fstest.MapFS{"00043_baseline.sql": &fstest.MapFile{Data: data}}
	}
	return history
}

// Exercise the published baseline with data, including a failed
// retirement of the legacy authorization table and a subsequent retry.
func TestMigrationUpgrade(t *testing.T) {
	db, p := migrationFixture(t)
	ctx := t.Context()
	runSQL := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	// Read the released SQL without shipping obsolete migrations in the binary.
	const snapshot = "c83f2031587115c2e2359b9b53836d9508ac0041:migrations/"
	show := func(name string) []byte {
		t.Helper()
		data, err := exec.Command("git", "show", snapshot+name).Output()
		if err != nil {
			t.Fatalf("read historical %s (requires full Git history): %v", name, err)
		}
		return data
	}
	files := fstest.MapFS{}
	for _, line := range strings.Split(strings.TrimSpace(string(show("checksums.sha256"))), "\n") {
		name := strings.Fields(line)[1]
		files[name] = &fstest.MapFile{Data: show(name)}
	}
	history := developmentBaselines(t)
	const previous = "00061_baseinit.sql"
	data, err := exec.Command("git", "show", "26e994569336a84ed0ac8106707bcfb677ce4c78:migrations/"+previous).Output()
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != "c5ad686cb8e7d4b170f904bb61b7813ee5de8f3afde06a4ae01129c73821f0fe" {
		t.Fatalf("cannot verify historical %s: %v", previous, err)
	}
	history[61] = fstest.MapFS{previous: &fstest.MapFile{Data: data}}
	const latest = "00062_baseinit.sql"
	data, err = exec.Command("git", "show", "e592aab394526c116088c4a7565755e8086e82f7:migrations/"+latest).Output()
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != "4a9c7db53022aabf121536c287cea699f38b236db5eca75e7935360015bbcfed" {
		t.Fatalf("cannot verify historical %s: %v", latest, err)
	}
	history[62] = fstest.MapFS{latest: &fstest.MapFile{Data: data}}
	const configBase = "00063_baseinit.sql"
	data, err = exec.Command("git", "show", "d0b6663eb4cf3f4ca58c6093d0f3f2fe438d2a58:migrations/"+configBase).Output()
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != "a11f859406f40a76ca7dd848ce6183fe1e7b14daac2d0f73f3f26c61cd8840a9" {
		t.Fatalf("cannot verify historical %s: %v", configBase, err)
	}
	history[63] = fstest.MapFS{configBase: &fstest.MapFile{Data: data}}
	const settingsBase = "00064_baseinit.sql"
	data, err = exec.Command("git", "show", "762a2206eda57384a4b943cd1adc34a1c7d113b8:migrations/"+settingsBase).Output()
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != "a463ad79411cb97babd9668bfb84f3bbc242ee4130d70432cd111c37b2a87c59" {
		t.Fatal("cannot verify 00064", err)
	}
	history[64] = fstest.MapFS{settingsBase: &fstest.MapFile{Data: data}}
	for version := int64(33); version <= 64; version++ {
		if version == 60 { // Never released.
			continue
		}
		t.Run(fmt.Sprintf("from_%05d", version), func(t *testing.T) {
			db, p := migrationFixture(t)
			source := files
			if version >= 43 {
				source = history[version]
			} else if version >= 41 {
				const name = "00041_baseline.sql"
				data, err := exec.Command("git", "show", "ec88e2697bf77b0a2f16248a589607497edf9064:migrations/"+name).Output()
				if err != nil {
					t.Fatal(err)
				}
				file := name
				if version == 42 {
					// 00042 was deployed from the working tree. Rebuild its exact bytes from the released 00041 plus its additive delta.
					file = "00042_baseline.sql"
					sql := strings.Replace(string(data), "33 AND 40", "33 AND 41", 1)
					data = []byte(strings.Replace(sql, "\nEND;\n$baseline$", `

    IF prior_version < 42 THEN
        ALTER TABLE sys_role ADD COLUMN disallow_console boolean NOT NULL DEFAULT false,
            ADD CONSTRAINT super_admin_console CHECK (code <> 'SUPER_ADMIN' OR NOT disallow_console);
        -- Keep existing administrators and explicitly configured grants intact.
        UPDATE sys_role r SET disallow_console = true
        WHERE r.code IN ('REGISTERED_USER', (SELECT value FROM sys_parameter WHERE key = 'sys.user.register.role'))
          AND r.code <> 'SUPER_ADMIN' AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = r.id);
    END IF;
`+"END;\n$baseline$", 1))
					if fmt.Sprintf("%x", sha256.Sum256(data)) != "2e25c5e1efc1682442b60d23e8309d8524946bbd04b8ff7a62f05fb3e354fe3f" {
						t.Fatal("historical 00042 checksum mismatch")
					}
				}
				source = fstest.MapFS{file: &fstest.MapFile{Data: data}}
			}
			legacy, err := goose.NewProvider(goose.DialectPostgres, db, source)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = legacy.UpTo(ctx, version); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, "INSERT INTO sys_user (username,display_name,password_hash,activation_code_hash) VALUES ('pending','Pending','unused','code')"); err != nil {
				t.Fatal(err)
			}
			if version == 42 {
				_, err = db.ExecContext(ctx, `INSERT INTO sys_role(code,name,disallow_console) VALUES ('migrate_reader','Reader',false),('migrate_restricted','Restricted',true);
 INSERT INTO sys_role_menu(role_id,menu_id) SELECT r.id,m.id FROM sys_role r CROSS JOIN sys_menu m WHERE r.code LIKE 'migrate_%' AND m.permission_code IN ('system:user:list','system:user:read','system:menu:read');
 UPDATE sys_menu SET status='DISABLED' WHERE permission_code='system:user:list'`)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = p.Up(ctx); err == nil || !strings.Contains(err.Error(), "inactive menu grant") {
					t.Fatalf("inactive grant migration did not abort: %v", err)
				}
				if _, err = db.ExecContext(ctx, "UPDATE sys_menu SET status='ENABLED' WHERE permission_code='system:user:list'"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 43 {
				if _, err := db.ExecContext(ctx, "UPDATE sys_parameter SET description='custom' WHERE key='sys.user.register.role'"); err != nil {
					t.Fatal(err)
				}
			}
			if version >= 52 {
				if _, err = db.ExecContext(ctx, "INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id,public_path,storage_path) VALUES('kept.PNG','stable','image/png',1,1,'/files/2026/01/2026-01-01-stable.png','uploads/stable')"); err != nil {
					t.Fatal(err)
				}
			} else if version == 51 {
				if _, err = db.ExecContext(ctx, "INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id,public_path) VALUES('kept.PNG','stable','image/png',1,1,'/files/2026/01/2026-01-01-stable.png')"); err != nil {
					t.Fatal(err)
				}
			} else if version >= 46 {
				if _, err = db.ExecContext(ctx, "INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id) VALUES('kept.PNG','stable','image/png',1,1)"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 48 {
				if _, err = db.ExecContext(ctx, "UPDATE sys_user SET phone_number='13800000000' WHERE username='pending'"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 49 {
				if _, err = db.ExecContext(ctx, "UPDATE sys_parameter SET value='true' WHERE key='sys.user.login.sms.enabled'; UPDATE sys_user SET phone_number='13800000000', verified_phone='+8613800000000' WHERE username='pending'"); err != nil {
					t.Fatal(err)
				}
			}
			if version >= 59 {
				if _, err = db.ExecContext(ctx, `INSERT INTO site_attachment_group(name) VALUES('kept'); UPDATE site_attachment SET s3_detached=true,group_id=1 WHERE object_key='stable';`); err != nil {
					t.Fatal(err)
				}
			}
			if version == 58 {
				if _, err = db.ExecContext(ctx, "INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id,public_path,storage_path) VALUES('kept.txt','kept','text/plain',10,1,'/files/2026/01/kept.txt','files/2026/01/kept.txt')"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 57 {
				if _, err = db.ExecContext(ctx, "UPDATE sys_user SET profile_links='[\"https://example.org\"]', profile_link_icons='[\"brand-github\"]' WHERE username='pending'"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 56 {
				if _, err = db.ExecContext(ctx, `UPDATE sys_user SET profile_links='["https://example.org"]' WHERE username='pending'`); err != nil {
					t.Fatal(err)
				}
			}
			if version == 55 {
				if _, err = db.ExecContext(ctx, `INSERT INTO sys_workspace_layout(user_id,device,version,widgets) SELECT id,device,3,'[{"id":"activity"}]' FROM sys_user CROSS JOIN (VALUES ('desktop'),('mobile')) AS devices(device) WHERE username='pending'`); err != nil {
					t.Fatal(err)
				}
			}
			if version >= 53 && version < 55 {
				if _, err := db.ExecContext(ctx, "INSERT INTO site_user_avatar(user_id,attachment_id) SELECT u.id,a.id FROM sys_user u CROSS JOIN site_attachment a WHERE u.username='pending' AND a.object_key='stable'"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 53 {
				if _, err := db.ExecContext(ctx, "UPDATE sys_parameter SET value='true' WHERE key='sys.user.register.enabled'"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 61 || version == 62 {
				if _, err := db.ExecContext(ctx, `INSERT INTO sys_parameter(key,value_type,value,version) VALUES
					('ui.home_theme','JSON','{"palette":"mint","portrait":"large","navigation":true,"motion":true,"username":false,"bio":true,"links":false,"profile":false,"messages":true,"designer":"test","shortcuts":[{"text":"Home","url":"/"}],"extension":{"css":"body{}"}}',7),
					('ui.console_theme','JSON','{"console":{"appearance":"dark","light":"default","dark":"graphite","allow_appearance":false,"allow_theme":false},"personal":{"appearance":"light","light":"default","dark":"default","allow_appearance":false,"allow_theme":false},"custom":[]}',4),
					('ui.unrelated','JSON','{}',2)`); err != nil {
					t.Fatal(err)
				}
				if version == 62 {
					if _, err := db.ExecContext(ctx, `UPDATE sys_parameter SET value=(value::jsonb || '{"enabled":true}')::text WHERE key='ui.home_theme'`); err != nil {
						t.Fatal(err)
					}
				}
			}
			if version == 64 {
				_, err = db.ExecContext(ctx, `INSERT INTO sys_parameter(key,value_type,value,version) VALUES('client.setting','STRING','preserved',7);
 UPDATE sys_config SET value=jsonb_set(value,'{ttl}','420'),version=8,parameter_meta=jsonb_set(parameter_meta,'{sys.email.code.ttl,version}','6') WHERE type='auth' AND key='email_verification';`)
				if err != nil {
					t.Fatal(err)
				}
			}
			if version == 63 {
				_, err = db.ExecContext(ctx, `UPDATE site_notifier SET settings='{"enabled":true,"host":"smtp.test"}',credentials='encrypted-fixture',version=8 WHERE channel='email';
				INSERT INTO site_storage_policy(name,provider,prefix,connection) VALUES('migrated-policy','minio','migrated','encrypted-policy');
				UPDATE site_upload_defaults SET admin_policy=1,personal_policy=1,personal_group=1,avatar_policy=1,version=4;
				UPDATE sys_parameter SET value='admin，Foo,测试',version=6 WHERE key='sys.user.register.reserved';
				INSERT INTO sys_config(type,key,value,version) VALUES('theme','profile','{"bio":false}',12);`)
				if err != nil {
					t.Fatal(err)
				}
			}
			if applied, err := p.Up(ctx); err != nil || len(applied) != 1 {
				t.Fatalf("upgrade: %v %v", applied, err)
			}
			if version == 61 || version == 62 {
				var ok bool
				err := db.QueryRowContext(ctx, `SELECT
					(SELECT value=to_jsonb($1::boolean) AND version=7 FROM sys_config WHERE type='site' AND key='home_enabled')
					AND (SELECT count(*)=5 AND bool_and(version=7 AND NOT (value ? 'enabled')) FROM sys_config WHERE type='theme')
					AND (SELECT value->>'designer'='test' FROM sys_config WHERE type='theme' AND key='footer')
					AND (SELECT value->'extension'->>'css'='body{}' FROM sys_config WHERE type='theme' AND key='extension')
					AND (SELECT count(*)=3 AND bool_and(version=4) FROM sys_config WHERE type='console' AND key IN ('console','custom','personal'))
					AND NOT EXISTS (SELECT FROM sys_parameter WHERE key IN ('ui.home_theme','ui.console_theme'))
					AND EXISTS (SELECT FROM sys_parameter WHERE key='ui.unrelated' AND version=2)`, version == 62).Scan(&ok)
				if err != nil || !ok {
					t.Fatal("theme migration", err)
				}
			}
			if version >= 59 {
				var kept bool
				if err := db.QueryRowContext(ctx, "SELECT s3_detached AND group_id=1 AND storage_path='uploads/stable' FROM site_attachment WHERE object_key='stable'").Scan(&kept); err != nil || !kept {
					t.Fatal("previous attachment changed", err)
				}
				if _, err := db.ExecContext(ctx, "INSERT INTO site_attachment(name,object_key,media_type,size_bytes,policy_id,public_path,storage_path) VALUES('dup','duplicate','image/png',1,1,'/dup','uploads/stable')"); err == nil || !strings.Contains(err.Error(), "site_attachment_policy_path_idx") {
					t.Fatal("duplicate path allowed", err)
				}
				if applied, err := p.Up(ctx); err != nil || len(applied) != 0 {
					t.Fatal("repeated migration", err)
				}
			}
			if version == 58 {
				var attached bool
				if err = db.QueryRowContext(ctx, "SELECT NOT s3_detached AND public_path='/'||storage_path FROM site_attachment WHERE object_key='kept'").Scan(&attached); err != nil || !attached {
					t.Fatal("existing attachment visibility changed", err)
				}
			}
			if version == 57 {
				var icon string
				if err = db.QueryRowContext(ctx, "SELECT profile_link_icons->>0 FROM sys_user WHERE username='pending' AND profile_links->>0='https://example.org'").Scan(&icon); err != nil || icon != "brand-github" {
					t.Fatal("lost profile link or icon", err)
				}
				if _, err = db.ExecContext(ctx, "UPDATE sys_user SET profile_link_icons=to_jsonb(array_fill('brand-github'::text, ARRAY[10])) WHERE username='pending'"); err != nil {
					t.Fatal(err)
				}
			}
			if version == 56 {
				var preserved bool
				if err = db.QueryRowContext(ctx, `SELECT profile_links='["https://example.org"]'::jsonb AND profile_link_icons='[]'::jsonb FROM sys_user WHERE username='pending'`).Scan(&preserved); err != nil || !preserved {
					t.Fatal("lost prior profile links", err)
				}
			}
			if version >= 46 {
				var count int
				if err = db.QueryRowContext(ctx, "SELECT count(*) FROM site_attachment a JOIN site_storage_policy p ON p.id=a.policy_id WHERE a.object_key='stable' AND a.storage_path='uploads/stable' AND a.public_path LIKE '/files/____/__/____-__-__-stable.png' AND p.options='{}' AND p.secret_ref IS NULL").Scan(&count); err != nil || count != 1 {
					t.Fatal("lost legacy attachment", err)
				}
			}
			if version == 55 {
				var n int
				if err = db.QueryRowContext(ctx, `SELECT count(*) FROM sys_workspace_layout WHERE device IN ('desktop','mobile') AND version=3 AND widgets='[{"id":"activity"}]'::jsonb`).Scan(&n); err != nil || n != 2 {
					t.Fatal("lost prior workspace layouts", err)
				}
				if _, err = db.ExecContext(ctx, "INSERT INTO sys_workspace_layout(user_id,device,widgets) SELECT id,'tablet','[]' FROM sys_user WHERE username='pending'"); err != nil {
					t.Fatal(err)
				}
			}
			if version >= 53 && version < 55 {
				var hidden bool
				if err := db.QueryRowContext(ctx, "SELECT is_avatar FROM site_attachment WHERE object_key='stable'").Scan(&hidden); err != nil || !hidden {
					t.Fatal("avatar migration", err)
				}
			}
			if version == 63 {
				var ok bool
				err = db.QueryRowContext(ctx, `SELECT
				EXISTS(SELECT FROM sys_config c JOIN sys_secret s ON s.name=c.secret_ref WHERE type='notification' AND key='email' AND c.version=8 AND value->>'host'='smtp.test' AND s.ciphertext='encrypted-fixture')
				AND EXISTS(SELECT FROM storage_policy_config WHERE name='migrated-policy' AND connection='encrypted-policy')
				AND EXISTS(SELECT FROM upload_config WHERE admin_policy=1 AND personal_group=1 AND personal_policy=1 AND avatar_policy=1 AND version=4)
				AND EXISTS(SELECT FROM sys_config WHERE type='theme' AND key='profile' AND version=12 AND value='{"bio":false}')
				AND EXISTS(SELECT FROM sys_config WHERE type='user' AND key='registration' AND value->'reserved_names'='["admin","Foo","测试"]' AND version=6)
				AND to_regclass('parameter_catalog') IS NULL
				AND to_regclass('site_upload_defaults') IS NULL AND to_regclass('site_notifier') IS NULL`).Scan(&ok)
				if err != nil || !ok {
					t.Fatal("00063 settings migration", err)
				}
			}
			if version == 64 {
				var ok bool
				err = db.QueryRowContext(ctx, `SELECT to_regclass('parameter_catalog') IS NULL AND NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid='sys_parameter'::regclass AND attname='required' AND NOT attisdropped)
 AND EXISTS (SELECT FROM sys_parameter WHERE key='client.setting' AND version=7 AND value='preserved')
 AND EXISTS (SELECT FROM sys_config WHERE type='auth' AND key='email_verification' AND version=8 AND value->>'ttl'='420' AND parameter_meta->'sys.email.code.ttl'->>'version'='6')`).Scan(&ok)
				if err != nil || !ok {
					t.Fatal("00064 custom parameter / settings migration", err)
				}
			}
			var open bool
			if err = db.QueryRowContext(ctx, "SELECT (value->>'enabled')::boolean FROM sys_config WHERE type='user' AND key='registration'").Scan(&open); err != nil || open != (version == 53) {
				t.Fatal("registration state", open, err)
			}
			var code string
			err = db.QueryRowContext(ctx, `SELECT activation_code_hash FROM sys_user WHERE username='pending' AND NOT email_verified AND verified_phone=CASE WHEN $1 THEN '+8613800000000' ELSE '' END AND (SELECT value->>'enabled' FROM sys_config WHERE type='auth' AND key='sms_login')=CASE WHEN $1 THEN 'true' ELSE 'false' END AND (SELECT value->>'enabled' FROM sys_config WHERE type='auth' AND key='sms_recovery')='false' AND (SELECT value->>'sms_enabled' FROM sys_config WHERE type='user' AND key='registration')='false'
 AND (SELECT count(*) FROM sys_config WHERE type='notification')=2 AND (SELECT count(*) FROM upload_config)=1 AND to_regclass('site_menu') IS NOT NULL AND to_regclass('site_attachment') IS NOT NULL AND to_regclass('sys_notification_preference') IS NOT NULL AND to_regclass('sys_login_device') IS NOT NULL AND to_regclass('sys_message') IS NOT NULL AND to_regclass('sys_workspace_layout') IS NOT NULL AND to_regclass('open_auth_code') IS NULL AND to_regclass('sys_business_cache_pending') IS NULL
 AND to_regclass('open_grant_code_digest_idx') IS NOT NULL
 AND to_regclass('sys_operation_log_request_idx') IS NOT NULL
 AND (SELECT count(*) FROM pg_constraint WHERE conrelid IN ('open_client'::regclass,'open_grant'::regclass,'open_consent'::regclass) AND confrelid IN ('open_application'::regclass,'open_client'::regclass) AND confdeltype='c')=3`, version == 49).Scan(&code)
			want := "revoked"
			if version >= 40 {
				want = "code"
			}
			if err != nil || code != want {
				t.Fatalf("upgrade from %d: code %q, error %v", version, code, err)
			}
			if version == 42 {
				var count int
				if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sys_role_permission p JOIN sys_role r ON r.id=p.role_id WHERE p.permission_code IN ('system:user:list','system:user:read') AND r.disallow_console=(r.code='migrate_restricted') AND to_regclass('sys_menu') IS NULL AND to_regclass('sys_role_menu') IS NULL AND (SELECT count(*) FROM sys_role_permission)=4`).Scan(&count); err != nil || count != 4 {
					t.Fatalf("migrated grants %d: %v", count, err)
				}
			}
			var description string
			expected := "注册默认角色编码。只允许启用且未授予管理权限的普通角色。"
			if version == 43 {
				expected = "custom"
			}
			if err := db.QueryRowContext(ctx, "SELECT parameter_meta->'sys.user.register.role'->>'description' FROM sys_config WHERE type='user' AND key='registration'").Scan(&description); err != nil || description != expected {
				t.Fatalf("role parameter description %q: %v", description, err)
			}
			var restricted bool
			if err := db.QueryRowContext(ctx, "SELECT disallow_console FROM sys_role WHERE code='REGISTERED_USER'").Scan(&restricted); err != nil || !restricted {
				t.Fatalf("registration role: restricted=%v error=%v", restricted, err)
			}
		})
	}
	legacy, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		t.Fatal(err)
	}
	up := func(version int64) {
		t.Helper()
		if _, err := legacy.UpTo(ctx, version); err != nil {
			t.Fatal(err)
		}
	}
	up(33)
	runSQL("INSERT INTO sys_user (username, display_name, password_hash) VALUES ('upgrade', 'Upgrade', 'unused')")
	runSQL("UPDATE sys_parameter SET value='Upgrade' WHERE key='ui.app_name'")
	runSQL("INSERT INTO sys_user (username,display_name,password_hash,activation_code_hash,activation_expires_at) VALUES ('pending','Pending','obsolete','old-code',now()+interval '1 hour')")
	up(36)
	runSQL("INSERT INTO open_application(name) VALUES ('Upgrade')")
	runSQL(`INSERT INTO open_client(application_id,client_id,kind,name,redirect_uris,origins,scopes,dictionaries,secret_digest)
 SELECT id,'upgrade','SPA','Example','[]','[]','[]','[]','' FROM open_application`)
	runSQL(`INSERT INTO open_auth_code(digest,client_id,user_id,session_version,client_version,redirect_uri,scopes,nonce,challenge,expires_at)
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
	runSQL("UPDATE open_auth_code SET expires_at=now()-interval '1 minute'")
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
	err = db.QueryRowContext(ctx, `SELECT to_regclass('open_auth_code') IS NULL
 AND to_regclass('sys_business_cache_pending') IS NULL
 AND EXISTS (SELECT 1 FROM sys_user WHERE username='upgrade' AND NOT email_verified AND password_hash='unused' AND session_version=1)
 AND NOT EXISTS (SELECT 1 FROM sys_parameter WHERE key='sys.init.password')
 AND EXISTS (SELECT 1 FROM sys_user WHERE username='pending' AND activation_code_hash='revoked' AND activation_expires_at IS NULL AND password_hash='' AND session_version=2)
 AND EXISTS (SELECT 1 FROM sys_config WHERE type='user' AND key='registration' AND value->>'email_enabled'='false')
 AND EXISTS (SELECT 1 FROM sys_config WHERE type='console' AND key='basic' AND value->>'app_name'='Upgrade')
 AND EXISTS (SELECT 1 FROM open_client WHERE client_id='upgrade')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("upgrade postconditions failed: %v", err)
	}
}
