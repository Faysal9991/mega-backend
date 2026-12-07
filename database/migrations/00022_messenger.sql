-- +goose Up
-- +goose StatementBegin
CREATE SEQUENCE app.messenger_activity;
CREATE TABLE app.messenger_conversations(id text PRIMARY KEY,low_id text NOT NULL REFERENCES app.identity_accounts(id),high_id text NOT NULL REFERENCES app.identity_accounts(id),next_seq bigint NOT NULL DEFAULT 0 CHECK(next_seq>=0),revision bigint NOT NULL DEFAULT 0 CHECK(revision>=0),activity bigint NOT NULL DEFAULT nextval('app.messenger_activity'),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(low_id,high_id),CHECK(low_id<high_id));
CREATE TABLE app.messenger_members(conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),account_id text NOT NULL REFERENCES app.identity_accounts(id),activity bigint NOT NULL,unread bigint NOT NULL DEFAULT 0 CHECK(unread BETWEEN 0 AND 10000),delivered_seq bigint NOT NULL DEFAULT 0,seen_seq bigint NOT NULL DEFAULT 0,delivered_at timestamptz,seen_at timestamptz,PRIMARY KEY(conversation_id,account_id),CHECK(seen_seq<=delivered_seq));
CREATE INDEX messenger_member_list ON app.messenger_members(account_id,activity DESC,conversation_id DESC);
CREATE TABLE app.messenger_messages(id text PRIMARY KEY,conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),seq bigint NOT NULL CHECK(seq>0),sender_id text NOT NULL REFERENCES app.identity_accounts(id),body text NOT NULL CHECK(octet_length(body)<=16384),asset_id text REFERENCES app.delivery_assets(id),reply_id text,revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),deleted boolean NOT NULL DEFAULT false,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),edited_at timestamptz,deleted_at timestamptz,delivered_at timestamptz,seen_at timestamptz,UNIQUE(conversation_id,seq),UNIQUE(conversation_id,id),FOREIGN KEY(conversation_id,reply_id) REFERENCES app.messenger_messages(conversation_id,id));
CREATE INDEX messenger_incoming_receipts ON app.messenger_messages(conversation_id,sender_id,seq) WHERE NOT deleted AND seen_at IS NULL;
CREATE INDEX messenger_asset_reference ON app.messenger_messages(asset_id) WHERE asset_id IS NOT NULL;
CREATE TABLE app.messenger_pending(conversation_id text NOT NULL,recipient text NOT NULL REFERENCES app.identity_accounts(id),seq bigint NOT NULL,PRIMARY KEY(conversation_id,recipient,seq),FOREIGN KEY(conversation_id,seq) REFERENCES app.messenger_messages(conversation_id,seq));
CREATE INDEX messenger_pending_message ON app.messenger_pending(conversation_id,seq);
CREATE TABLE app.messenger_hidden(conversation_id text NOT NULL,message_id text NOT NULL,account_id text NOT NULL REFERENCES app.identity_accounts(id),PRIMARY KEY(conversation_id,message_id,account_id),FOREIGN KEY(conversation_id,message_id) REFERENCES app.messenger_messages(conversation_id,id));
CREATE TABLE app.messenger_edits(message_id text NOT NULL REFERENCES app.messenger_messages(id),revision bigint NOT NULL,body text NOT NULL,edited_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(message_id,revision));
CREATE TABLE app.messenger_reactions(conversation_id text NOT NULL,message_id text NOT NULL,actor_id text NOT NULL REFERENCES app.identity_accounts(id),emoji text NOT NULL CHECK(octet_length(emoji) BETWEEN 1 AND 32),PRIMARY KEY(message_id,actor_id),FOREIGN KEY(conversation_id,message_id) REFERENCES app.messenger_messages(conversation_id,id));
CREATE TABLE app.messenger_devices(conversation_id text NOT NULL,account_id text NOT NULL,installation_id text NOT NULL REFERENCES app.identity_installations(id),delivered_seq bigint NOT NULL DEFAULT 0,seen_seq bigint NOT NULL DEFAULT 0,PRIMARY KEY(conversation_id,account_id,installation_id),FOREIGN KEY(conversation_id,account_id) REFERENCES app.messenger_members(conversation_id,account_id));
CREATE TABLE app.messenger_events(id text PRIMARY KEY,conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),revision bigint NOT NULL,event_type text NOT NULL,message_id text,actor_id text NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(conversation_id,revision));
CREATE TABLE app.messenger_commands(actor_id text NOT NULL REFERENCES app.identity_accounts(id),key text NOT NULL,fingerprint text NOT NULL,result jsonb NOT NULL,PRIMARY KEY(actor_id,key));
CREATE TABLE app.messenger_reports(id text PRIMARY KEY,conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),message_id text,actor_id text NOT NULL REFERENCES app.identity_accounts(id),reason text NOT NULL CHECK(reason IN('spam','abuse','other')),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),FOREIGN KEY(conversation_id,message_id) REFERENCES app.messenger_messages(conversation_id,id));
CREATE UNLOGGED TABLE app.messenger_typing(conversation_id text NOT NULL REFERENCES app.messenger_conversations(id),actor_id text NOT NULL REFERENCES app.identity_accounts(id),expires_at timestamptz NOT NULL,PRIMARY KEY(conversation_id,actor_id));
CREATE INDEX messenger_typing_expiry ON app.messenger_typing(expires_at);
CREATE TABLE app.personal_last_seen(account_id text PRIMARY KEY REFERENCES app.identity_accounts(id) ON DELETE CASCADE,last_seen_at timestamptz NOT NULL);
CREATE FUNCTION app.record_personal_last_seen() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 -- Coalesce aggregate writes; hot-path polls normally take no shared last-seen
 -- row lock. Online authority still comes from the existing live leases.
 IF EXISTS(SELECT 1 FROM app.personal_last_seen WHERE account_id=NEW.account_id AND last_seen_at>clock_timestamp()-interval '15 seconds') THEN RETURN NEW;END IF;
 INSERT INTO app.personal_last_seen VALUES(NEW.account_id,clock_timestamp()) ON CONFLICT(account_id) DO UPDATE SET last_seen_at=greatest(app.personal_last_seen.last_seen_at,excluded.last_seen_at);RETURN NEW;END $$;
CREATE TRIGGER personal_last_seen AFTER INSERT OR UPDATE ON app.ws_connections FOR EACH ROW EXECUTE FUNCTION app.record_personal_last_seen();
CREATE FUNCTION app.messenger_visible(viewer text,conversation text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM app.messenger_conversations c JOIN app.identity_accounts a ON a.id=c.low_id JOIN app.identity_accounts b ON b.id=c.high_id WHERE c.id=conversation AND viewer IN(c.low_id,c.high_id) AND a.status='active' AND b.status='active' AND EXISTS(SELECT 1 FROM app.social_edges f WHERE f.owner_id=c.low_id AND f.peer_id=c.high_id AND f.kind='friend') AND EXISTS(SELECT 1 FROM app.social_edges f WHERE f.owner_id=c.high_id AND f.peer_id=c.low_id AND f.kind='friend') AND NOT EXISTS(SELECT 1 FROM app.social_edges x WHERE x.kind='block' AND ((x.owner_id=c.low_id AND x.peer_id=c.high_id) OR (x.owner_id=c.high_id AND x.peer_id=c.low_id)))); $$;
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted','messenger_event'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect','withdrawal_method_logo','messenger_image'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('avatar','agency_logo','gift_thumbnail','withdrawal_method_logo','messenger_image') AND package_id IS NULL) OR (purpose NOT IN('avatar','agency_logo','gift_thumbnail','withdrawal_method_logo','messenger_image') AND package_id IS NOT NULL));
REVOKE ALL ON FUNCTION app.record_personal_last_seen(),app.messenger_visible(text,text) FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT,UPDATE ON app.messenger_conversations,app.messenger_members,app.messenger_messages,app.messenger_devices TO %I',r);
 EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON app.messenger_pending,app.messenger_hidden,app.messenger_reactions,app.messenger_typing TO %I',r);
 EXECUTE format('GRANT SELECT,INSERT ON app.messenger_edits,app.messenger_events,app.messenger_commands,app.messenger_reports TO %I',r);
 EXECUTE format('GRANT UPDATE(body) ON app.messenger_edits TO %I',r);
 EXECUTE format('GRANT SELECT ON app.personal_last_seen TO %I',r);
 EXECUTE format('GRANT USAGE ON SEQUENCE app.messenger_activity TO %I',r);
 EXECUTE format('GRANT EXECUTE ON FUNCTION app.messenger_visible(text,text) TO %I',r);
END $$;
CREATE OR REPLACE FUNCTION app.notification_after_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.notifications WHERE account_id=NEW.account_id AND (expires_at<=statement_timestamp() OR sequence IN(SELECT sequence FROM app.notifications WHERE account_id=NEW.account_id ORDER BY sequence DESC OFFSET 1000));
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload)
 SELECT md5(NEW.id||d.installation_id||d.revision::text),'push',NEW.id||':'||d.installation_id||':'||d.revision::text,jsonb_build_object('notification_id',NEW.id,'installation_id',d.installation_id,'revision',d.revision)
 FROM app.push_devices d JOIN app.notification_preferences p ON p.account_id=d.account_id
 WHERE d.account_id=NEW.account_id AND (NEW.kind<>'messenger_event' OR (NEW.payload->>'event_type'='message_sent' AND NEW.payload->>'actor_id'<>NEW.account_id)) AND CASE NEW.kind WHEN 'gift_received' THEN p.gift_received WHEN 'agency_decision' THEN p.agency_decision WHEN 'room_invitation' THEN p.room_invitation WHEN 'admin_announcement' THEN p.admin_announcement ELSE p.account_event END
 ORDER BY d.installation_id LIMIT 10 ON CONFLICT(topic,aggregate_id) DO NOTHING;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION app.personal_realtime_maintenance() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.messenger_typing WHERE (conversation_id,actor_id) IN(SELECT conversation_id,actor_id FROM app.messenger_typing WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
 DELETE FROM app.delivery_outbox WHERE id IN(SELECT o.id FROM app.delivery_outbox o WHERE (o.topic='push' AND NOT EXISTS(SELECT 1 FROM app.notifications n WHERE n.id=o.payload->>'notification_id') OR o.topic='notification_fanout' AND o.created_at<clock_timestamp()-interval '30 days') AND (o.state<>'running' OR o.lease_until<clock_timestamp()) ORDER BY o.created_at LIMIT 100);
 DELETE FROM app.ws_connections WHERE id IN(SELECT id FROM app.ws_connections WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
 DELETE FROM app.notifications WHERE id IN(SELECT id FROM app.notifications WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.messenger_conversations) OR EXISTS(SELECT 1 FROM app.messenger_commands) OR EXISTS(SELECT 1 FROM app.messenger_reports) OR EXISTS(SELECT 1 FROM app.personal_last_seen) OR EXISTS(SELECT 1 FROM app.delivery_assets WHERE purpose='messenger_image') OR EXISTS(SELECT 1 FROM app.notifications WHERE kind='messenger_event') THEN RAISE EXCEPTION 'messenger rollback requires reviewed private-content/audit/attachment recovery';END IF;END $$;
DROP TRIGGER personal_last_seen ON app.ws_connections;
DROP FUNCTION app.record_personal_last_seen(),app.messenger_visible(text,text);
DROP TABLE app.messenger_reports,app.messenger_commands,app.messenger_events,app.messenger_devices,app.messenger_reactions,app.messenger_edits,app.messenger_hidden,app.messenger_pending,app.messenger_typing,app.messenger_messages,app.messenger_members,app.messenger_conversations,app.personal_last_seen;
DROP SEQUENCE app.messenger_activity;
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_purpose_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_purpose_check CHECK(purpose IN('avatar','agency_logo','gift_thumbnail','package_logo','profile_frame','comment_frame','chat_bubble_frame','package_badge','entrance_effect','vehicle_effect','withdrawal_method_logo'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_package_purpose;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_package_purpose CHECK((purpose IN('avatar','agency_logo','gift_thumbnail','withdrawal_method_logo') AND package_id IS NULL) OR (purpose NOT IN('avatar','agency_logo','gift_thumbnail','withdrawal_method_logo') AND package_id IS NOT NULL));
CREATE OR REPLACE FUNCTION app.notification_after_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.notifications WHERE account_id=NEW.account_id AND (expires_at<=statement_timestamp() OR sequence IN(SELECT sequence FROM app.notifications WHERE account_id=NEW.account_id ORDER BY sequence DESC OFFSET 1000));
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload)
 SELECT md5(NEW.id||d.installation_id||d.revision::text),'push',NEW.id||':'||d.installation_id||':'||d.revision::text,jsonb_build_object('notification_id',NEW.id,'installation_id',d.installation_id,'revision',d.revision)
 FROM app.push_devices d JOIN app.notification_preferences p ON p.account_id=d.account_id
 WHERE d.account_id=NEW.account_id AND CASE NEW.kind WHEN 'gift_received' THEN p.gift_received WHEN 'agency_decision' THEN p.agency_decision WHEN 'room_invitation' THEN p.room_invitation WHEN 'admin_announcement' THEN p.admin_announcement ELSE p.account_event END
 ORDER BY d.installation_id LIMIT 10 ON CONFLICT(topic,aggregate_id) DO NOTHING;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION app.personal_realtime_maintenance() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.delivery_outbox WHERE id IN(SELECT o.id FROM app.delivery_outbox o WHERE (o.topic='push' AND NOT EXISTS(SELECT 1 FROM app.notifications n WHERE n.id=o.payload->>'notification_id') OR o.topic='notification_fanout' AND o.created_at<clock_timestamp()-interval '30 days') AND (o.state<>'running' OR o.lease_until<clock_timestamp()) ORDER BY o.created_at LIMIT 100);
 DELETE FROM app.ws_connections WHERE id IN(SELECT id FROM app.ws_connections WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
 DELETE FROM app.notifications WHERE id IN(SELECT id FROM app.notifications WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
END $$;
-- +goose StatementEnd
