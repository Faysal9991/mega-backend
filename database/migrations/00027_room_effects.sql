-- +goose Up
-- +goose StatementBegin
INSERT INTO app.access_capabilities(action,package_safe) VALUES('effects.manage',false),('effects.trigger',false);
CREATE TABLE app.effect_catalog(id text PRIMARY KEY,current_version text,gift_id text REFERENCES app.gift_catalog(id),enabled boolean NOT NULL DEFAULT false);
CREATE UNIQUE INDEX effect_gift_active ON app.effect_catalog(gift_id) WHERE enabled AND gift_id IS NOT NULL;
CREATE TABLE app.effect_versions(id text PRIMARY KEY,effect_id text NOT NULL REFERENCES app.effect_catalog(id),previous_id text REFERENCES app.effect_versions(id),name text NOT NULL CHECK(octet_length(name) BETWEEN 1 AND 128),effect_type text NOT NULL CHECK(effect_type~'^[a-z_]{1,32}$'),asset_id text NOT NULL REFERENCES app.delivery_assets(id),format text NOT NULL CHECK(format IN('png','gif','svga')),duration_ms integer NOT NULL CHECK(duration_ms BETWEEN 100 AND 30000),priority integer NOT NULL CHECK(priority BETWEEN 0 AND 100),enabled boolean NOT NULL,triggers text[] NOT NULL CHECK(cardinality(triggers) BETWEEN 1 AND 4 AND triggers<@ARRAY['admin_test','host_entrance','gift','scheduled_event']::text[]),gift_id text REFERENCES app.gift_catalog(id),valid_until timestamptz NOT NULL,actor_id text NOT NULL REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 256),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(effect_id,id),CHECK(('gift'=ANY(triggers))=(gift_id IS NOT NULL)));
ALTER TABLE app.effect_catalog ADD CONSTRAINT effect_current_version FOREIGN KEY(id,current_version) REFERENCES app.effect_versions(effect_id,id) DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX effect_asset_reference ON app.effect_versions(asset_id);
CREATE TABLE app.event_effect_links(event_id text PRIMARY KEY REFERENCES app.scheduled_events(id),effect_id text NOT NULL REFERENCES app.effect_catalog(id));
CREATE TABLE app.effect_streams(session_id text PRIMARY KEY,room_id text NOT NULL REFERENCES app.live_rooms(id),revision bigint NOT NULL CHECK(revision>0));
CREATE TABLE app.room_effect_events(id text PRIMARY KEY,room_id text NOT NULL REFERENCES app.live_rooms(id),session_id text NOT NULL REFERENCES app.effect_streams(session_id),sequence bigint NOT NULL CHECK(sequence>0),effect_id text NOT NULL,effect_version_id text NOT NULL,actor_id text NOT NULL REFERENCES app.identity_accounts(id),source_kind text NOT NULL CHECK(source_kind IN('test','gift')),source_id text NOT NULL,created_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,payload jsonb NOT NULL CHECK(octet_length(payload::text)<=2048),FOREIGN KEY(effect_id,effect_version_id) REFERENCES app.effect_versions(effect_id,id),UNIQUE(session_id,sequence),UNIQUE(source_kind,source_id),CHECK(expires_at>created_at AND expires_at<=created_at+interval '30 seconds'));
CREATE INDEX effect_session_page ON app.room_effect_events(session_id,sequence);
CREATE INDEX effect_expiry ON app.room_effect_events(expires_at,id);
CREATE INDEX effect_room_rate ON app.room_effect_events(room_id,created_at DESC);
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment','notification_fanout','private_call','event_notice','room_effect','gift_effect'));
CREATE FUNCTION app.queue_gift_effect() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ DECLARE v text; BEGIN
 SELECT c.current_version INTO v FROM app.effect_catalog c WHERE c.gift_id=NEW.gift_id AND c.enabled;
 IF v IS NOT NULL THEN INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload) VALUES(md5('gift-effect:'||NEW.operation_id),'gift_effect',NEW.operation_id,jsonb_build_object('operation_id',NEW.operation_id,'effect_version_id',v)) ON CONFLICT(topic,aggregate_id) DO NOTHING;END IF;RETURN NEW;END $$;
CREATE TRIGGER queue_gift_effect AFTER INSERT ON app.room_gifts FOR EACH ROW EXECUTE FUNCTION app.queue_gift_effect();
REVOKE ALL ON FUNCTION app.queue_gift_effect() FROM PUBLIC;
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('room_effect','event_poster','avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect','withdrawal_method_logo','messenger_image','feed_image'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('room_effect','event_poster','avatar','agency_logo','gift_thumbnail','withdrawal_method_logo','messenger_image','feed_image') AND package_id IS NULL) OR (purpose NOT IN('room_effect','event_poster','avatar','agency_logo','gift_thumbnail','withdrawal_method_logo','messenger_image','feed_image') AND package_id IS NOT NULL));
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT,UPDATE ON app.effect_catalog,app.effect_streams,app.event_effect_links TO %I',r);
 EXECUTE format('GRANT SELECT,INSERT ON app.effect_versions,app.room_effect_events TO %I',r);
 EXECUTE format('GRANT DELETE ON app.room_effect_events TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.effect_catalog) OR EXISTS(SELECT 1 FROM app.room_effect_events) OR EXISTS(SELECT 1 FROM app.delivery_assets WHERE purpose='room_effect') OR EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic IN('room_effect','gift_effect')) OR EXISTS(SELECT 1 FROM app.access_audit WHERE action LIKE 'effects.%') OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission LIKE 'effects.%') OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action LIKE 'effects.%') THEN RAISE EXCEPTION 'retained effects require reviewed recovery before rollback';END IF;END $$;
DROP TRIGGER queue_gift_effect ON app.room_gifts;DROP FUNCTION app.queue_gift_effect();
DROP TABLE app.room_effect_events,app.effect_streams,app.event_effect_links;
ALTER TABLE app.effect_catalog DROP CONSTRAINT effect_current_version;
DROP TABLE app.effect_versions,app.effect_catalog;
DELETE FROM app.access_capabilities WHERE action IN('effects.manage','effects.trigger');
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment','notification_fanout','private_call','event_notice'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('event_poster','avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect','withdrawal_method_logo','messenger_image','feed_image'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('event_poster','avatar','agency_logo','gift_thumbnail','withdrawal_method_logo','messenger_image','feed_image') AND package_id IS NULL) OR (purpose NOT IN('event_poster','avatar','agency_logo','gift_thumbnail','withdrawal_method_logo','messenger_image','feed_image') AND package_id IS NOT NULL));
-- +goose StatementEnd
