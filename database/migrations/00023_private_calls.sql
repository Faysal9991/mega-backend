-- +goose Up
-- +goose StatementBegin
INSERT INTO app.access_capabilities(action,package_safe) VALUES('calls.terminate',false);
CREATE TABLE app.private_calls(id text PRIMARY KEY,conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),caller_id text NOT NULL REFERENCES app.identity_accounts(id),callee_id text NOT NULL REFERENCES app.identity_accounts(id),call_type text NOT NULL CHECK(call_type IN('audio','video')),state text NOT NULL CHECK(state IN('ringing','accepted','connecting','connected','reconnecting','rejected','cancelled','busy','missed','ended','failed')),revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),epoch bigint NOT NULL DEFAULT 1 CHECK(epoch BETWEEN 1 AND 16),evidence_version bigint NOT NULL DEFAULT 0 CHECK(evidence_version>=0),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),accepted_at timestamptz,media_connected_at timestamptz,ended_at timestamptz,reason text NOT NULL DEFAULT '',deadline timestamptz NOT NULL,next_recovery_at timestamptz NOT NULL DEFAULT clock_timestamp(),last_observed_at timestamptz,segment_started_at timestamptz,duration_ms bigint NOT NULL DEFAULT 0 CHECK(duration_ms>=0),cleanup_pending boolean NOT NULL DEFAULT false,pricing_policy_ref text CHECK(pricing_policy_ref IS NULL),CHECK(caller_id<>callee_id),CHECK(accepted_at IS NULL OR accepted_at>=created_at),CHECK(media_connected_at IS NULL OR (accepted_at IS NOT NULL AND media_connected_at>=accepted_at)),CHECK(ended_at IS NULL OR ended_at>=created_at));
ALTER TABLE app.messenger_events ADD COLUMN call_id text REFERENCES app.private_calls(id);
CREATE INDEX private_call_recovery ON app.private_calls(next_recovery_at,id);
CREATE TABLE app.private_call_members(call_id text NOT NULL REFERENCES app.private_calls(id),account_id text NOT NULL REFERENCES app.identity_accounts(id),installation_id text REFERENCES app.identity_installations(id),session_id text REFERENCES app.identity_sessions(id),identity text NOT NULL UNIQUE,participant_sid text NOT NULL DEFAULT '',joined_at timestamptz,left_at timestamptz,last_provider_at timestamptz,PRIMARY KEY(call_id,account_id));
CREATE TABLE app.private_call_slots(account_id text PRIMARY KEY REFERENCES app.identity_accounts(id),call_id text NOT NULL REFERENCES app.private_calls(id));
CREATE INDEX private_call_slot_call ON app.private_call_slots(call_id);
CREATE TABLE app.private_call_rooms(call_id text NOT NULL REFERENCES app.private_calls(id),epoch bigint NOT NULL CHECK(epoch BETWEEN 1 AND 16),room_name text NOT NULL UNIQUE,provider_sid text NOT NULL DEFAULT '',ready boolean NOT NULL DEFAULT false,closed boolean NOT NULL DEFAULT false,reap_until timestamptz NOT NULL DEFAULT (clock_timestamp()+interval '15 minutes'),last_token_expires_at timestamptz,PRIMARY KEY(call_id,epoch));
CREATE TABLE app.private_call_history(account_id text NOT NULL REFERENCES app.identity_accounts(id),call_id text NOT NULL REFERENCES app.private_calls(id),created_at timestamptz NOT NULL,PRIMARY KEY(account_id,call_id));
CREATE INDEX private_call_history_page ON app.private_call_history(account_id,created_at DESC,call_id DESC);
CREATE TABLE app.private_call_events(id text PRIMARY KEY,call_id text NOT NULL REFERENCES app.private_calls(id),revision bigint NOT NULL,state text NOT NULL,reason text NOT NULL,source text NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(call_id,revision));
CREATE TABLE app.private_call_evidence(event_id text PRIMARY KEY,call_id text NOT NULL REFERENCES app.private_calls(id),epoch bigint NOT NULL,fingerprint text NOT NULL,event_type text NOT NULL,room_sid text NOT NULL,identity text NOT NULL,participant_sid text NOT NULL,provider_at timestamptz NOT NULL,received_at timestamptz NOT NULL DEFAULT clock_timestamp(),disposition text NOT NULL);
CREATE TABLE app.private_call_segments(call_id text NOT NULL REFERENCES app.private_calls(id),segment bigint NOT NULL,epoch bigint NOT NULL,started_at timestamptz NOT NULL,ended_at timestamptz,CHECK(ended_at IS NULL OR ended_at>=started_at),PRIMARY KEY(call_id,segment));
CREATE UNIQUE INDEX private_call_open_segment ON app.private_call_segments(call_id) WHERE ended_at IS NULL;
CREATE TABLE app.private_call_commands(actor_id text NOT NULL REFERENCES app.identity_accounts(id),key text NOT NULL,fingerprint text NOT NULL,result jsonb NOT NULL,PRIMARY KEY(actor_id,key));
CREATE TABLE app.private_call_reports(id text PRIMARY KEY,call_id text NOT NULL REFERENCES app.private_calls(id),actor_id text NOT NULL REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(reason IN('spam','abuse','other')),created_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE FUNCTION app.private_call_immutable() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN
 IF ROW(NEW.id,NEW.conversation_id,NEW.caller_id,NEW.callee_id,NEW.call_type,NEW.created_at,NEW.pricing_policy_ref) IS DISTINCT FROM ROW(OLD.id,OLD.conversation_id,OLD.caller_id,OLD.callee_id,OLD.call_type,OLD.created_at,OLD.pricing_policy_ref) OR (OLD.accepted_at IS NOT NULL AND NEW.accepted_at IS DISTINCT FROM OLD.accepted_at) OR (OLD.media_connected_at IS NOT NULL AND NEW.media_connected_at IS DISTINCT FROM OLD.media_connected_at) OR NEW.duration_ms<OLD.duration_ms OR NEW.revision<OLD.revision OR NEW.epoch<OLD.epoch OR (OLD.ended_at IS NOT NULL AND ROW(NEW.state,NEW.accepted_at,NEW.media_connected_at,NEW.ended_at,NEW.reason,NEW.duration_ms) IS DISTINCT FROM ROW(OLD.state,OLD.accepted_at,OLD.media_connected_at,OLD.ended_at,OLD.reason,OLD.duration_ms)) THEN RAISE EXCEPTION 'immutable private call metadata';END IF;RETURN NEW;END $$;
CREATE TRIGGER private_call_immutable BEFORE UPDATE ON app.private_calls FOR EACH ROW EXECUTE FUNCTION app.private_call_immutable();
CREATE FUNCTION app.private_call_visible(viewer text,call text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT EXISTS(SELECT 1 FROM app.private_calls c WHERE current_database()='biho_live_test' AND c.id=call AND viewer IN(c.caller_id,c.callee_id) AND app.messenger_visible(viewer,c.conversation_id)); $$;
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted','messenger_event','call_event'));
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment','notification_fanout','private_call'));
REVOKE ALL ON FUNCTION app.private_call_immutable(),app.private_call_visible(text,text) FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT,UPDATE ON app.private_calls,app.private_call_members,app.private_call_rooms TO %I',r);
 EXECUTE format('GRANT SELECT,INSERT,DELETE ON app.private_call_slots TO %I',r);
 EXECUTE format('GRANT SELECT,INSERT ON app.private_call_history,app.private_call_events,app.private_call_evidence,app.private_call_segments,app.private_call_commands,app.private_call_reports TO %I',r);
 EXECUTE format('GRANT UPDATE(ended_at) ON app.private_call_segments TO %I',r);
 EXECUTE format('GRANT EXECUTE ON FUNCTION app.private_call_visible(text,text) TO %I',r);
END $$;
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
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.private_calls) OR EXISTS(SELECT 1 FROM app.private_call_commands) OR EXISTS(SELECT 1 FROM app.notifications WHERE kind='call_event') OR EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic='private_call') OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission='calls.terminate') OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action='calls.terminate') OR EXISTS(SELECT 1 FROM app.access_audit WHERE action='calls.terminate') THEN RAISE EXCEPTION 'private call rollback requires reviewed retained evidence/room/audit recovery';END IF;END $$;
DROP TRIGGER private_call_immutable ON app.private_calls;
DROP FUNCTION app.private_call_immutable(),app.private_call_visible(text,text);
ALTER TABLE app.messenger_events DROP COLUMN call_id;
DROP TABLE app.private_call_reports,app.private_call_commands,app.private_call_segments,app.private_call_evidence,app.private_call_events,app.private_call_history,app.private_call_rooms,app.private_call_slots,app.private_call_members,app.private_calls;
DELETE FROM app.access_capabilities WHERE action='calls.terminate';
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted','messenger_event'));
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment','notification_fanout'));
CREATE OR REPLACE FUNCTION app.notification_after_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.notifications WHERE account_id=NEW.account_id AND (expires_at<=statement_timestamp() OR sequence IN(SELECT sequence FROM app.notifications WHERE account_id=NEW.account_id ORDER BY sequence DESC OFFSET 1000));
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload)
 SELECT md5(NEW.id||d.installation_id||d.revision::text),'push',NEW.id||':'||d.installation_id||':'||d.revision::text,jsonb_build_object('notification_id',NEW.id,'installation_id',d.installation_id,'revision',d.revision)
 FROM app.push_devices d JOIN app.notification_preferences p ON p.account_id=d.account_id
 WHERE d.account_id=NEW.account_id AND (NEW.kind<>'messenger_event' OR (NEW.payload->>'event_type'='message_sent' AND NEW.payload->>'actor_id'<>NEW.account_id)) AND CASE NEW.kind WHEN 'gift_received' THEN p.gift_received WHEN 'agency_decision' THEN p.agency_decision WHEN 'room_invitation' THEN p.room_invitation WHEN 'admin_announcement' THEN p.admin_announcement ELSE p.account_event END
 ORDER BY d.installation_id LIMIT 10 ON CONFLICT(topic,aggregate_id) DO NOTHING;
 RETURN NEW;
END $$;
-- +goose StatementEnd
