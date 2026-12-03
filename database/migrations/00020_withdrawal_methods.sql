-- +goose Up
-- +goose StatementBegin
INSERT INTO app.access_capabilities(action,package_safe) VALUES('withdrawals.methods.manage',false);
CREATE TABLE app.withdrawal_methods(id text PRIMARY KEY CHECK(id ~ '^[0-9a-f]{32}$'),slug text NOT NULL UNIQUE CHECK(slug ~ '^[a-z][a-z0-9_]{0,31}$'),current_version_id text,created_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE TABLE app.withdrawal_method_versions(id text PRIMARY KEY CHECK(id ~ '^[0-9a-f]{32}$'),method_id text NOT NULL REFERENCES app.withdrawal_methods(id),previous_id text REFERENCES app.withdrawal_method_versions(id),config jsonb NOT NULL CHECK(jsonb_typeof(config)='object' AND octet_length(config::text)<=8192),logo_asset_id text REFERENCES app.delivery_assets(id),enabled boolean NOT NULL,display_order integer NOT NULL CHECK(display_order BETWEEN 0 AND 1000000),actor_id text NOT NULL REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 500),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(method_id,id));
ALTER TABLE app.withdrawal_methods ADD CONSTRAINT withdrawal_method_current FOREIGN KEY(id,current_version_id) REFERENCES app.withdrawal_method_versions(method_id,id);
CREATE INDEX withdrawal_method_logo_reference ON app.withdrawal_method_versions(logo_asset_id) WHERE logo_asset_id IS NOT NULL;
CREATE INDEX withdrawal_method_version_history ON app.withdrawal_method_versions(method_id,id);
CREATE INDEX withdrawal_method_order ON app.withdrawal_method_versions(display_order,method_id) WHERE enabled;
CREATE TABLE app.withdrawal_receiver_snapshots(withdrawal_id text PRIMARY KEY REFERENCES app.wallet_withdrawals(id),method_version_id text NOT NULL REFERENCES app.withdrawal_method_versions(id),method_snapshot jsonb NOT NULL CHECK(jsonb_typeof(method_snapshot)='object' AND octet_length(method_snapshot::text)<=8192),receiver_cipher bytea NOT NULL CHECK(octet_length(receiver_cipher) BETWEEN 30 AND 8192),masked_details jsonb NOT NULL CHECK(jsonb_typeof(masked_details)='object' AND octet_length(masked_details::text)<=4096),created_at timestamptz NOT NULL DEFAULT clock_timestamp());
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect','withdrawal_method_logo'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('avatar','agency_logo','gift_thumbnail','withdrawal_method_logo') AND package_id IS NULL) OR (purpose NOT IN('avatar','agency_logo','gift_thumbnail','withdrawal_method_logo') AND package_id IS NOT NULL));
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT ON app.withdrawal_methods,app.withdrawal_method_versions,app.withdrawal_receiver_snapshots TO %I',r);
 EXECUTE format('GRANT UPDATE(current_version_id) ON app.withdrawal_methods TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.withdrawal_methods) OR EXISTS(SELECT 1 FROM app.withdrawal_receiver_snapshots) OR EXISTS(SELECT 1 FROM app.delivery_assets WHERE purpose='withdrawal_method_logo') OR EXISTS(SELECT 1 FROM app.economy_commands WHERE kind='withdrawal_method') OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission='withdrawals.methods.manage') OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action='withdrawals.methods.manage') OR EXISTS(SELECT 1 FROM app.access_policy_versions WHERE roles::text LIKE '%withdrawals.methods.manage%') THEN RAISE EXCEPTION 'withdrawal methods rollback requires reviewed retained-data recovery';END IF;END $$;
DROP TABLE app.withdrawal_receiver_snapshots;
ALTER TABLE app.withdrawal_methods DROP CONSTRAINT withdrawal_method_current;
DROP TABLE app.withdrawal_method_versions,app.withdrawal_methods;
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('avatar','agency_logo','gift_thumbnail') AND package_id IS NULL) OR (purpose NOT IN('avatar','agency_logo','gift_thumbnail') AND package_id IS NOT NULL));
DELETE FROM app.access_capabilities WHERE action='withdrawals.methods.manage';
-- +goose StatementEnd
