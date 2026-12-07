-- +goose Up
-- +goose StatementBegin
INSERT INTO app.access_capabilities(action,package_safe) VALUES('calls.pricing.read',false),('calls.pricing.write',false);
CREATE TABLE app.call_price_versions(id text PRIMARY KEY,call_type text NOT NULL CHECK(call_type IN('audio','video')),revision bigint NOT NULL CHECK(revision>0),previous_id text,rate bigint CHECK(rate>=0),charges_requested boolean NOT NULL,unit text NOT NULL DEFAULT 'unassigned' CHECK(unit='unassigned'),actor_id text REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 256),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(call_type,revision),UNIQUE(call_type,id),FOREIGN KEY(call_type,previous_id) REFERENCES app.call_price_versions(call_type,id),CHECK((actor_id IS NULL AND previous_id IS NULL AND rate IS NULL AND NOT charges_requested AND revision=1) OR (actor_id IS NOT NULL AND previous_id IS NOT NULL AND rate IS NOT NULL AND revision>1)));
INSERT INTO app.call_price_versions(id,call_type,revision,charges_requested,reason) VALUES('00000000000000000000000000002401','audio',1,false,'Unconfigured pricing metadata'),('00000000000000000000000000002402','video',1,false,'Unconfigured pricing metadata');
CREATE TABLE app.call_price_heads(call_type text PRIMARY KEY,version_id text NOT NULL,FOREIGN KEY(call_type,version_id) REFERENCES app.call_price_versions(call_type,id));
INSERT INTO app.call_price_heads SELECT call_type,id FROM app.call_price_versions;
CREATE TABLE app.call_price_commands(actor_id text NOT NULL REFERENCES app.identity_accounts(id),key text NOT NULL CHECK(octet_length(key) BETWEEN 1 AND 64),fingerprint text NOT NULL,version_id text NOT NULL REFERENCES app.call_price_versions(id),PRIMARY KEY(actor_id,key));
CREATE TABLE app.call_price_quotes(id text PRIMARY KEY,actor_id text NOT NULL REFERENCES app.identity_accounts(id),session_id text NOT NULL REFERENCES app.identity_sessions(id),conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),call_type text NOT NULL,version_id text NOT NULL,key text NOT NULL CHECK(octet_length(key) BETWEEN 1 AND 64),fingerprint text NOT NULL,created_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,CHECK(expires_at>created_at AND expires_at<=created_at+interval '1 minute'),FOREIGN KEY(call_type,version_id) REFERENCES app.call_price_versions(call_type,id),UNIQUE(actor_id,key));
CREATE TABLE app.call_billing_snapshots(call_id text PRIMARY KEY REFERENCES app.private_calls(id),version_id text NOT NULL REFERENCES app.call_price_versions(id),quote_id text UNIQUE REFERENCES app.call_price_quotes(id),created_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE TABLE app.call_billing_receipts(call_id text PRIMARY KEY REFERENCES app.call_billing_snapshots(call_id),revision bigint NOT NULL CHECK(revision>0),call_revision bigint NOT NULL CHECK(call_revision>0),state text NOT NULL CHECK(state IN('disabled','blocked_policy','closed_no_charge')),gate_reason text NOT NULL CHECK(gate_reason IN('policy_disabled','financial_acceptance_required')),evidence_state text NOT NULL CHECK(evidence_state IN('not_available','unproven','discontinuous')),observed_ms bigint NOT NULL CHECK(observed_ms>=0),updated_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE FUNCTION app.call_receipt_immutable() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN IF OLD.state='closed_no_charge' OR NEW.call_id<>OLD.call_id OR NEW.revision<=OLD.revision OR NEW.call_revision<=OLD.call_revision OR NEW.observed_ms<OLD.observed_ms THEN RAISE EXCEPTION 'immutable or nonmonotonic call receipt';END IF;RETURN NEW;END $$;
CREATE TRIGGER call_receipt_immutable BEFORE UPDATE ON app.call_billing_receipts FOR EACH ROW EXECUTE FUNCTION app.call_receipt_immutable();
REVOKE ALL ON FUNCTION app.call_receipt_immutable() FROM PUBLIC;
CREATE TABLE app.call_billing_events(id text PRIMARY KEY,call_id text NOT NULL REFERENCES app.call_billing_receipts(call_id),revision bigint NOT NULL CHECK(revision>0),state text NOT NULL CHECK(state IN('disabled','blocked_policy','closed_no_charge')),gate_reason text NOT NULL CHECK(gate_reason IN('policy_disabled','financial_acceptance_required')),evidence_state text NOT NULL CHECK(evidence_state IN('not_available','unproven','discontinuous')),call_revision bigint NOT NULL CHECK(call_revision>0),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(call_id,revision));
CREATE TABLE app.call_payment_intents(id text PRIMARY KEY,actor_id text NOT NULL REFERENCES app.identity_accounts(id),call_id text NOT NULL REFERENCES app.call_billing_snapshots(call_id),action text NOT NULL CHECK(action IN('reserve','charge','settle','refund')),key text NOT NULL CHECK(octet_length(key) BETWEEN 1 AND 64),fingerprint text NOT NULL,state text NOT NULL CHECK(state IN('disabled','blocked_policy')),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(actor_id,key));
CREATE FUNCTION app.call_money_enabled() RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$ SELECT false $$;
REVOKE ALL ON FUNCTION app.call_money_enabled() FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT ON app.call_price_versions,app.call_price_commands,app.call_price_quotes,app.call_billing_snapshots,app.call_billing_events,app.call_payment_intents TO %I',r);
 EXECUTE format('GRANT SELECT ON app.call_price_heads,app.call_billing_receipts TO %I',r);
 EXECUTE format('GRANT UPDATE(version_id) ON app.call_price_heads TO %I',r);
 EXECUTE format('GRANT INSERT ON app.call_billing_receipts TO %I',r);
 EXECUTE format('GRANT UPDATE(revision,call_revision,state,gate_reason,evidence_state,observed_ms,updated_at) ON app.call_billing_receipts TO %I',r);
 EXECUTE format('GRANT EXECUTE ON FUNCTION app.call_money_enabled() TO %I',r);
END $$;
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted','messenger_event','call_event','call_billing'));
CREATE OR REPLACE FUNCTION app.notification_after_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.notifications WHERE account_id=NEW.account_id AND (expires_at<=statement_timestamp() OR sequence IN(SELECT sequence FROM app.notifications WHERE account_id=NEW.account_id ORDER BY sequence DESC OFFSET 1000));
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload)
 SELECT md5(NEW.id||d.installation_id||d.revision::text),'push',NEW.id||':'||d.installation_id||':'||d.revision::text,jsonb_build_object('notification_id',NEW.id,'installation_id',d.installation_id,'revision',d.revision)
 FROM app.push_devices d JOIN app.notification_preferences p ON p.account_id=d.account_id
 WHERE d.account_id=NEW.account_id AND NEW.kind<>'call_billing' AND (NEW.kind<>'messenger_event' OR (NEW.payload->>'event_type'='message_sent' AND NEW.payload->>'actor_id'<>NEW.account_id)) AND (NEW.kind<>'call_event' OR (NEW.payload->>'state'='ringing' AND NEW.payload->>'actor_id'<>NEW.account_id)) AND CASE NEW.kind WHEN 'gift_received' THEN p.gift_received WHEN 'agency_decision' THEN p.agency_decision WHEN 'room_invitation' THEN p.room_invitation WHEN 'admin_announcement' THEN p.admin_announcement ELSE p.account_event END
 ORDER BY d.installation_id LIMIT 10 ON CONFLICT(topic,aggregate_id) DO NOTHING;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.call_price_versions WHERE actor_id IS NOT NULL) OR EXISTS(SELECT 1 FROM app.call_price_quotes) OR EXISTS(SELECT 1 FROM app.call_billing_snapshots) OR EXISTS(SELECT 1 FROM app.call_price_commands) OR EXISTS(SELECT 1 FROM app.notifications WHERE kind='call_billing') OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission IN('calls.pricing.read','calls.pricing.write')) OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action IN('calls.pricing.read','calls.pricing.write')) OR EXISTS(SELECT 1 FROM app.access_audit WHERE action IN('calls.pricing.read','calls.pricing.write')) THEN RAISE EXCEPTION 'call pricing rollback requires reviewed retained pricing/audit recovery';END IF;END $$;
DROP TRIGGER call_receipt_immutable ON app.call_billing_receipts;
DROP FUNCTION app.call_receipt_immutable();
DROP TABLE app.call_payment_intents,app.call_billing_events,app.call_billing_receipts,app.call_billing_snapshots,app.call_price_quotes,app.call_price_commands,app.call_price_heads,app.call_price_versions;
DROP FUNCTION app.call_money_enabled();
DELETE FROM app.access_capabilities WHERE action IN('calls.pricing.read','calls.pricing.write');
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted','messenger_event','call_event'));
CREATE OR REPLACE FUNCTION app.notification_after_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.notifications WHERE account_id=NEW.account_id AND (expires_at<=statement_timestamp() OR sequence IN(SELECT sequence FROM app.notifications WHERE account_id=NEW.account_id ORDER BY sequence DESC OFFSET 1000));
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload)
 SELECT md5(NEW.id||d.installation_id||d.revision::text),'push',NEW.id||':'||d.installation_id||':'||d.revision::text,jsonb_build_object('notification_id',NEW.id,'installation_id',d.installation_id,'revision',d.revision)
 FROM app.push_devices d JOIN app.notification_preferences p ON p.account_id=d.account_id
 WHERE d.account_id=NEW.account_id AND (NEW.kind<>'messenger_event' OR (NEW.payload->>'event_type'='message_sent' AND NEW.payload->>'actor_id'<>NEW.account_id)) AND (NEW.kind<>'call_event' OR (NEW.payload->>'state'='ringing' AND NEW.payload->>'actor_id'<>NEW.account_id)) AND CASE NEW.kind WHEN 'gift_received' THEN p.gift_received WHEN 'agency_decision' THEN p.agency_decision WHEN 'room_invitation' THEN p.room_invitation WHEN 'admin_announcement' THEN p.admin_announcement ELSE p.account_event END
 ORDER BY d.installation_id LIMIT 10 ON CONFLICT(topic,aggregate_id) DO NOTHING;
 RETURN NEW;
END $$;
-- +goose StatementEnd
