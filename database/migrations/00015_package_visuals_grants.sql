-- +goose Up
-- +goose StatementBegin
INSERT INTO app.access_capabilities(action,package_safe) VALUES('packages.grant',false),('packages.revoke',false);
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_declared_type_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_declared_type_check CHECK(declared_type IN('image/png','image/jpeg','image/gif'));
ALTER TABLE app.delivery_assets ADD COLUMN package_id text REFERENCES app.package_catalog(id),
 ADD COLUMN format text NOT NULL DEFAULT 'png' CHECK(format IN('png','gif')),
 ADD COLUMN frame_count integer NOT NULL DEFAULT 1 CHECK(frame_count BETWEEN 1 AND 120),
 ADD COLUMN duration_ms integer NOT NULL DEFAULT 0 CHECK(duration_ms BETWEEN 0 AND 30000),
 ADD COLUMN transparent boolean NOT NULL DEFAULT false,
 ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('avatar','agency_logo','gift_thumbnail') AND package_id IS NULL) OR (purpose NOT IN('avatar','agency_logo','gift_thumbnail') AND package_id IS NOT NULL));
CREATE TABLE app.package_visual_versions(
 id text PRIMARY KEY,package_id text NOT NULL REFERENCES app.package_catalog(id) ON DELETE CASCADE,
 previous_id text,priority integer NOT NULL CHECK(priority BETWEEN 0 AND 1000000),
 bubble_color text NOT NULL CHECK(bubble_color='' OR bubble_color ~ '^#[0-9A-F]{6}$'),
 actor_id text NOT NULL REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 500),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(package_id,id));
CREATE TABLE app.package_visual_heads(package_id text PRIMARY KEY REFERENCES app.package_catalog(id) ON DELETE CASCADE,
 version_id text NOT NULL,FOREIGN KEY(package_id,version_id) REFERENCES app.package_visual_versions(package_id,id));
CREATE TABLE app.package_visual_assets(version_id text NOT NULL REFERENCES app.package_visual_versions(id) ON DELETE CASCADE,
 category text NOT NULL CHECK(category IN('logo','profile_frame','comment_frame','chat_bubble_frame','badge','entrance','vehicle')),
 asset_id text NOT NULL REFERENCES app.delivery_assets(id),PRIMARY KEY(version_id,category));
CREATE INDEX package_visual_asset_reference ON app.package_visual_assets(asset_id);
CREATE INDEX package_visual_history ON app.package_visual_versions(package_id,id);
ALTER TABLE app.package_entitlements DROP CONSTRAINT package_entitlements_source_check;
ALTER TABLE app.package_entitlements ADD CONSTRAINT package_entitlements_source_check CHECK(source IN('purchase','direct','admin_grant'));
ALTER TABLE app.package_commands DROP CONSTRAINT package_commands_kind_check;
ALTER TABLE app.package_commands ADD CONSTRAINT package_commands_kind_check CHECK(kind IN('save','grant','revoke','extend','visuals'));
CREATE TABLE app.package_admin_grants(
 id text PRIMARY KEY REFERENCES app.package_entitlements(id) ON DELETE CASCADE,
 version_id text NOT NULL REFERENCES app.package_versions(id),actor_id text NOT NULL REFERENCES app.identity_accounts(id),
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 500),created_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE TABLE app.package_grant_operations(
 id text PRIMARY KEY,grant_id text NOT NULL REFERENCES app.package_admin_grants(id) ON DELETE CASCADE,
 revision bigint NOT NULL CHECK(revision>0),kind text NOT NULL CHECK(kind IN('grant','extend','revoke')),
 entitlement_id text REFERENCES app.package_entitlements(id) ON DELETE CASCADE,
 actor_id text NOT NULL REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 500),
 starts_at timestamptz NOT NULL,expires_at timestamptz NOT NULL CHECK(expires_at>starts_at),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(grant_id,revision),UNIQUE(entitlement_id));
CREATE INDEX package_entitlement_account_history ON app.package_entitlements(account_id,id);
CREATE INDEX package_grant_segment ON app.package_grant_operations(entitlement_id) WHERE entitlement_id IS NOT NULL;
CREATE TRIGGER capability_visuals AFTER INSERT OR UPDATE OR DELETE ON app.package_visual_heads FOR EACH STATEMENT EXECUTE FUNCTION app.capability_changed();
DO $$ DECLARE r text:=current_database()||'_app'; BEGIN
 EXECUTE format('GRANT SELECT,INSERT ON app.package_visual_versions,app.package_visual_heads,app.package_visual_assets,app.package_admin_grants,app.package_grant_operations TO %I',r);
 EXECUTE format('GRANT UPDATE(version_id) ON app.package_visual_heads TO %I',r);
 EXECUTE format('GRANT UPDATE(format,frame_count,duration_ms,transparent) ON app.delivery_assets TO %I',r);
END $$;
CREATE OR REPLACE FUNCTION app.wallet_post(op text,ids text[],amounts bigint[]) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o app.wallet_operations%ROWTYPE; p app.package_purchases%ROWTYPE; b bigint; k text; i integer;
BEGIN
 SELECT * INTO STRICT o FROM app.wallet_operations WHERE id=op;
 IF o.kind<>'package_purchase' THEN PERFORM app.wallet_post_existing(op,ids,amounts); RETURN; END IF;
 SELECT * INTO STRICT p FROM app.package_purchases WHERE operation_id=op;
 IF o.actor_id<>o.target_id OR o.actor_id<>p.account_id OR o.amount<>p.price OR o.fee<>0 OR o.policy_id IS NOT NULL OR o.reference<>p.entitlement_id OR o.policy_snapshot<>jsonb_build_object('accounting_policy','platform_full_no_vat','package_version_id',p.version_id) OR NOT EXISTS(SELECT 1 FROM app.package_financial_policies WHERE id='00000000000000000000000000000002' AND mode='platform_full_no_vat') OR NOT EXISTS(SELECT 1 FROM app.package_versions v JOIN app.package_entitlements e ON e.id=p.entitlement_id WHERE v.id=p.version_id AND v.package_id=p.package_id AND v.price=p.price AND v.active AND EXISTS(SELECT 1 FROM app.package_catalog c WHERE c.id=v.package_id AND c.current_version=v.id) AND e.account_id=p.account_id AND e.package_id=p.package_id AND e.source='purchase' AND e.starts_at>=o.created_at AND e.expires_at=e.starts_at+v.duration_seconds*interval '1 second') THEN RAISE EXCEPTION 'invalid package accounting snapshot'; END IF;
 IF ids IS DISTINCT FROM ARRAY['platform:packages','user:'||o.actor_id] OR amounts IS DISTINCT FROM ARRAY[o.amount,-o.amount] OR EXISTS(SELECT 1 FROM app.wallet_entries WHERE operation_id=op) THEN RAISE EXCEPTION 'invalid package postings'; END IF;
 PERFORM id FROM app.wallet_accounts WHERE id=ANY(ids) ORDER BY id FOR UPDATE;
 IF (SELECT starts_at FROM app.package_entitlements WHERE id=p.entitlement_id) IS DISTINCT FROM (SELECT GREATEST(o.created_at,COALESCE(max(e.expires_at),o.created_at)) FROM app.package_entitlements e WHERE e.account_id=p.account_id AND e.package_id=p.package_id AND e.source<>'admin_grant' AND e.id<>p.entitlement_id AND e.expires_at>o.created_at AND NOT EXISTS(SELECT 1 FROM app.package_revocations r WHERE r.entitlement_id=e.id)) THEN RAISE EXCEPTION 'package period must append after existing terms'; END IF;

 FOR i IN 1..2 LOOP
  SELECT balance,kind INTO STRICT b,k FROM app.wallet_accounts WHERE id=ids[i];
  IF b::numeric+amounts[i]::numeric<0 OR b::numeric+amounts[i]::numeric>9223372036854775807 THEN RAISE EXCEPTION USING ERRCODE='P0002',MESSAGE='wallet range or funds violation'; END IF;
  UPDATE app.wallet_accounts SET balance=balance+amounts[i] WHERE id=ids[i];
  INSERT INTO app.wallet_entries(operation_id,account_id,delta) VALUES(op,ids[i],amounts[i]);
 END LOOP;
 INSERT INTO app.package_profit(operation_id,diamonds,policy_id) VALUES(op,o.amount,'00000000000000000000000000000002');
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM app.package_visual_versions) OR EXISTS(SELECT 1 FROM app.package_admin_grants) OR EXISTS(SELECT 1 FROM app.package_entitlements WHERE source='admin_grant') OR EXISTS(SELECT 1 FROM app.package_commands WHERE kind IN('extend','visuals')) OR EXISTS(SELECT 1 FROM app.delivery_assets WHERE package_id IS NOT NULL OR format='gif' OR declared_type='image/gif') OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission IN('packages.grant','packages.revoke')) OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action IN('packages.grant','packages.revoke')) THEN RAISE EXCEPTION 'package visuals/grants rollback requires reviewed retained-data recovery';END IF;
END $$;
CREATE OR REPLACE FUNCTION app.wallet_post(op text,ids text[],amounts bigint[]) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o app.wallet_operations%ROWTYPE; p app.package_purchases%ROWTYPE; b bigint; k text; i integer;
BEGIN
 SELECT * INTO STRICT o FROM app.wallet_operations WHERE id=op;
 IF o.kind<>'package_purchase' THEN PERFORM app.wallet_post_existing(op,ids,amounts); RETURN; END IF;
 SELECT * INTO STRICT p FROM app.package_purchases WHERE operation_id=op;
 IF o.actor_id<>o.target_id OR o.actor_id<>p.account_id OR o.amount<>p.price OR o.fee<>0 OR o.policy_id IS NOT NULL OR o.reference<>p.entitlement_id OR o.policy_snapshot<>jsonb_build_object('accounting_policy','platform_full_no_vat','package_version_id',p.version_id) OR NOT EXISTS(SELECT 1 FROM app.package_financial_policies WHERE id='00000000000000000000000000000002' AND mode='platform_full_no_vat') OR NOT EXISTS(SELECT 1 FROM app.package_versions v JOIN app.package_entitlements e ON e.id=p.entitlement_id WHERE v.id=p.version_id AND v.package_id=p.package_id AND v.price=p.price AND v.active AND EXISTS(SELECT 1 FROM app.package_catalog c WHERE c.id=v.package_id AND c.current_version=v.id) AND e.account_id=p.account_id AND e.package_id=p.package_id AND e.source='purchase' AND e.starts_at>=o.created_at AND e.expires_at=e.starts_at+v.duration_seconds*interval '1 second') THEN RAISE EXCEPTION 'invalid package accounting snapshot'; END IF;
 IF ids IS DISTINCT FROM ARRAY['platform:packages','user:'||o.actor_id] OR amounts IS DISTINCT FROM ARRAY[o.amount,-o.amount] OR EXISTS(SELECT 1 FROM app.wallet_entries WHERE operation_id=op) THEN RAISE EXCEPTION 'invalid package postings'; END IF;
 PERFORM id FROM app.wallet_accounts WHERE id=ANY(ids) ORDER BY id FOR UPDATE;
 IF (SELECT starts_at FROM app.package_entitlements WHERE id=p.entitlement_id) IS DISTINCT FROM (SELECT GREATEST(o.created_at,COALESCE(max(e.expires_at),o.created_at)) FROM app.package_entitlements e WHERE e.account_id=p.account_id AND e.package_id=p.package_id AND e.id<>p.entitlement_id AND e.expires_at>o.created_at AND NOT EXISTS(SELECT 1 FROM app.package_revocations r WHERE r.entitlement_id=e.id)) THEN RAISE EXCEPTION 'package period must append after existing terms'; END IF;

 FOR i IN 1..2 LOOP
  SELECT balance,kind INTO STRICT b,k FROM app.wallet_accounts WHERE id=ids[i];
  IF b::numeric+amounts[i]::numeric<0 OR b::numeric+amounts[i]::numeric>9223372036854775807 THEN RAISE EXCEPTION USING ERRCODE='P0002',MESSAGE='wallet range or funds violation'; END IF;
  UPDATE app.wallet_accounts SET balance=balance+amounts[i] WHERE id=ids[i];
  INSERT INTO app.wallet_entries(operation_id,account_id,delta) VALUES(op,ids[i],amounts[i]);
 END LOOP;
 INSERT INTO app.package_profit(operation_id,diamonds,policy_id) VALUES(op,o.amount,'00000000000000000000000000000002');
END $$;

DROP TRIGGER capability_visuals ON app.package_visual_heads;
DROP INDEX IF EXISTS app.package_entitlement_account_history;
DROP TABLE app.package_grant_operations,app.package_admin_grants,app.package_visual_assets,app.package_visual_heads,app.package_visual_versions;
ALTER TABLE app.package_commands DROP CONSTRAINT package_commands_kind_check;
ALTER TABLE app.package_commands ADD CONSTRAINT package_commands_kind_check CHECK(kind IN('save','grant','revoke'));
ALTER TABLE app.package_entitlements DROP CONSTRAINT package_entitlements_source_check;
ALTER TABLE app.package_entitlements ADD CONSTRAINT package_entitlements_source_check CHECK(source IN('purchase','direct'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets DROP COLUMN package_id,DROP COLUMN format,DROP COLUMN frame_count,DROP COLUMN duration_ms,DROP COLUMN transparent;
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('avatar','agency_logo','gift_thumbnail'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_declared_type_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_declared_type_check CHECK(declared_type IN('image/png','image/jpeg'));
DELETE FROM app.access_capabilities WHERE action IN('packages.grant','packages.revoke');
-- +goose StatementEnd
