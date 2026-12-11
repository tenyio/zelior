-- +goose Up
ALTER TABLE open_client DROP CONSTRAINT open_client_application_id_fkey,
    ADD CONSTRAINT open_client_application_id_fkey FOREIGN KEY (application_id) REFERENCES open_application(id) ON DELETE CASCADE;
ALTER TABLE open_consent DROP CONSTRAINT open_consent_client_id_fkey,
    ADD CONSTRAINT open_consent_client_id_fkey FOREIGN KEY (client_id) REFERENCES open_client(id) ON DELETE CASCADE;
ALTER TABLE open_auth_code DROP CONSTRAINT open_auth_code_client_id_fkey,
    ADD CONSTRAINT open_auth_code_client_id_fkey FOREIGN KEY (client_id) REFERENCES open_client(id) ON DELETE CASCADE;
ALTER TABLE open_grant DROP CONSTRAINT open_grant_client_id_fkey,
    ADD CONSTRAINT open_grant_client_id_fkey FOREIGN KEY (client_id) REFERENCES open_client(id) ON DELETE CASCADE;
CREATE INDEX open_consent_client_idx ON open_consent (client_id);
CREATE INDEX open_auth_code_client_idx ON open_auth_code (client_id);

-- +goose Down
DROP INDEX open_auth_code_client_idx;
DROP INDEX open_consent_client_idx;
ALTER TABLE open_grant DROP CONSTRAINT open_grant_client_id_fkey,
    ADD CONSTRAINT open_grant_client_id_fkey FOREIGN KEY (client_id) REFERENCES open_client(id);
ALTER TABLE open_auth_code DROP CONSTRAINT open_auth_code_client_id_fkey,
    ADD CONSTRAINT open_auth_code_client_id_fkey FOREIGN KEY (client_id) REFERENCES open_client(id);
ALTER TABLE open_consent DROP CONSTRAINT open_consent_client_id_fkey,
    ADD CONSTRAINT open_consent_client_id_fkey FOREIGN KEY (client_id) REFERENCES open_client(id);
ALTER TABLE open_client DROP CONSTRAINT open_client_application_id_fkey,
    ADD CONSTRAINT open_client_application_id_fkey FOREIGN KEY (application_id) REFERENCES open_application(id);
