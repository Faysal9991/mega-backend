-- +goose Up
-- +goose StatementBegin
CREATE SEQUENCE app.notification_order_seq;
ALTER TABLE app.notifications ADD COLUMN sequence bigint,ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK(version=1),ADD COLUMN payload jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(payload)='object' AND octet_length(payload::text)<=2048),ADD COLUMN read_at timestamptz,ADD COLUMN expires_at timestamptz NOT NULL DEFAULT (statement_timestamp()+interval '30 days');
WITH ordered AS(SELECT id,row_number() OVER(ORDER BY created_at,id) n FROM app.notifications) UPDATE app.notifications n SET sequence=o.n FROM ordered o WHERE o.id=n.id;
SELECT setval('app.notification_order_seq',greatest(COALESCE((SELECT max(sequence) FROM app.notifications),0),1),EXISTS(SELECT 1 FROM app.notifications));
ALTER TABLE app.notifications ALTER COLUMN sequence SET NOT NULL,ALTER COLUMN sequence SET DEFAULT 0;
CREATE UNIQUE INDEX notification_sequence ON app.notifications(sequence);
CREATE INDEX notification_inbox_order ON app.notifications(account_id,sequence);
CREATE INDEX notification_unread ON app.notifications(account_id,sequence) WHERE read_at IS NULL;
CREATE INDEX notification_expiry ON app.notifications(expires_at);
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled'));
CREATE TABLE app.ws_connections(id text PRIMARY KEY,account_id text NOT NULL REFERENCES app.identity_accounts(id) ON DELETE CASCADE,installation_id text NOT NULL REFERENCES app.identity_installations(id) ON DELETE CASCADE,session_id text NOT NULL REFERENCES app.identity_sessions(id) ON DELETE CASCADE,access_hash text NOT NULL,instance_id text NOT NULL,created_at timestamptz NOT NULL DEFAULT statement_timestamp(),expires_at timestamptz NOT NULL);
CREATE INDEX ws_connection_account ON app.ws_connections(account_id,expires_at);
CREATE INDEX ws_connection_expiry ON app.ws_connections(expires_at);
-- Assign order AFTER acquiring a per-recipient lock, so a late commit cannot
-- appear behind a cursor already delivered for this recipient.
CREATE FUNCTION app.notification_before_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 PERFORM id FROM app.identity_accounts WHERE id=NEW.account_id FOR KEY SHARE;
 PERFORM pg_advisory_xact_lock(hashtextextended('notification-inbox:'||NEW.account_id,0));
 NEW.sequence:=nextval('app.notification_order_seq');RETURN NEW;
END $$;
CREATE TRIGGER notification_order BEFORE INSERT ON app.notifications FOR EACH ROW EXECUTE FUNCTION app.notification_before_insert();
CREATE FUNCTION app.notification_after_insert() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.notifications WHERE account_id=NEW.account_id AND (expires_at<=statement_timestamp() OR sequence IN(SELECT sequence FROM app.notifications WHERE account_id=NEW.account_id ORDER BY sequence DESC OFFSET 1000));
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload)
 SELECT md5(NEW.id||d.installation_id||d.revision::text),'push',NEW.id||':'||d.installation_id||':'||d.revision::text,jsonb_build_object('notification_id',NEW.id,'installation_id',d.installation_id,'revision',d.revision)
 FROM app.push_devices d JOIN app.notification_preferences p ON p.account_id=d.account_id
 WHERE d.account_id=NEW.account_id AND CASE NEW.kind WHEN 'gift_received' THEN p.gift_received WHEN 'agency_decision' THEN p.agency_decision WHEN 'room_invitation' THEN p.room_invitation WHEN 'admin_announcement' THEN p.admin_announcement ELSE p.account_event END
 ORDER BY d.installation_id LIMIT 10 ON CONFLICT(topic,aggregate_id) DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER notification_delivery AFTER INSERT ON app.notifications FOR EACH ROW EXECUTE FUNCTION app.notification_after_insert();
CREATE FUNCTION app.notify_package_operation() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 INSERT INTO app.notifications(id,account_id,kind,reference,payload)
 SELECT md5(NEW.id||e.account_id),e.account_id,CASE NEW.kind WHEN 'grant' THEN 'package_granted' WHEN 'extend' THEN 'package_extended' ELSE 'package_revoked' END,NEW.id,jsonb_build_object('package_id',e.package_id,'grant_id',NEW.grant_id)
 FROM app.package_entitlements e WHERE e.id=NEW.grant_id ON CONFLICT(account_id,kind,reference) DO NOTHING;RETURN NEW;
END $$;
CREATE TRIGGER notify_package_operation AFTER INSERT ON app.package_grant_operations FOR EACH ROW EXECUTE FUNCTION app.notify_package_operation();
CREATE FUNCTION app.notify_withdrawal_event() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 INSERT INTO app.notifications(id,account_id,kind,reference,payload)
 SELECT md5(NEW.id||w.account_id),w.account_id,'withdrawal_'||NEW.resulting_state,NEW.id,jsonb_build_object('withdrawal_id',w.id,'status',NEW.resulting_state,'settlement_state','not_configured')
 FROM app.wallet_withdrawals w WHERE w.id=NEW.withdrawal_id ON CONFLICT(account_id,kind,reference) DO NOTHING;RETURN NEW;
END $$;
CREATE TRIGGER notify_withdrawal_event AFTER INSERT ON app.wallet_withdrawal_events FOR EACH ROW EXECUTE FUNCTION app.notify_withdrawal_event();
REVOKE ALL ON FUNCTION app.notification_before_insert(),app.notification_after_insert(),app.notify_package_operation(),app.notify_withdrawal_event() FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON app.ws_connections TO %I',r);
 EXECUTE format('GRANT UPDATE(read_at) ON app.notifications TO %I',r);
END $$;
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment','notification_fanout'));
CREATE FUNCTION app.queue_package_notification() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE package text; revision text;
BEGIN
 IF TG_TABLE_NAME='package_catalog' THEN
  IF NEW.current_version IS NULL OR OLD.current_version IS NULL OR NEW.current_version IS NOT DISTINCT FROM OLD.current_version THEN RETURN NEW;END IF;
  package:=NEW.id;revision:=NEW.current_version;
 ELSE package:=NEW.package_id;revision:=NEW.version_id;END IF;
 INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload) VALUES(md5('notification-update:'||revision),'notification_fanout',revision,jsonb_build_object('package_id',package,'revision',revision,'cursor','')) ON CONFLICT(topic,aggregate_id) DO NOTHING;RETURN NEW;
END $$;
CREATE TRIGGER package_update_notification AFTER UPDATE OF current_version ON app.package_catalog FOR EACH ROW EXECUTE FUNCTION app.queue_package_notification();
CREATE TRIGGER package_visual_notification AFTER INSERT OR UPDATE ON app.package_visual_heads FOR EACH ROW EXECUTE FUNCTION app.queue_package_notification();
CREATE FUNCTION app.notify_entitlement() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e app.package_entitlements; event_kind text; event_ref text;
BEGIN
 IF TG_TABLE_NAME='package_entitlements' THEN e:=NEW;event_kind:='package_granted';event_ref:=NEW.id;
 ELSE SELECT * INTO e FROM app.package_entitlements WHERE id=NEW.entitlement_id;event_kind:='package_revoked';event_ref:=NEW.entitlement_id;END IF;
 IF e.source='admin_grant' THEN RETURN NEW;END IF;
 INSERT INTO app.notifications(id,account_id,kind,reference,payload) VALUES(md5(event_kind||event_ref),e.account_id,event_kind,event_ref,jsonb_build_object('package_id',e.package_id,'grant_id',e.id)) ON CONFLICT(account_id,kind,reference) DO NOTHING;RETURN NEW;
END $$;
CREATE TRIGGER entitlement_notification AFTER INSERT ON app.package_entitlements FOR EACH ROW EXECUTE FUNCTION app.notify_entitlement();
CREATE TRIGGER revocation_notification AFTER INSERT ON app.package_revocations FOR EACH ROW EXECUTE FUNCTION app.notify_entitlement();
-- One recipient per transaction: no multi-account lock inversion with existing
-- financial writers. Progress is fenced by the existing durable outbox lease.
CREATE FUNCTION app.notification_fanout_step(job_id text,lease text) RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE job app.delivery_outbox; recipient text;
BEGIN
 SELECT * INTO job FROM app.delivery_outbox WHERE id=job_id AND topic='notification_fanout' AND state='running' AND lease_id=lease AND lease_until>clock_timestamp() FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'inactive notification fanout lease';END IF;
 SELECT e.account_id INTO recipient FROM app.package_entitlements e JOIN app.identity_accounts a ON a.id=e.account_id
 WHERE e.package_id=job.payload->>'package_id' AND e.account_id>coalesce(job.payload->>'cursor','') AND a.status='active' AND e.starts_at<=clock_timestamp() AND e.expires_at>clock_timestamp() AND NOT EXISTS(SELECT 1 FROM app.package_revocations r WHERE r.entitlement_id=e.id)
 ORDER BY e.account_id LIMIT 1;
 IF recipient IS NULL THEN RETURN true;END IF;
 INSERT INTO app.notifications(id,account_id,kind,reference,payload) VALUES(md5(job.id||recipient),recipient,'package_updated',job.aggregate_id,jsonb_build_object('package_id',job.payload->>'package_id')) ON CONFLICT(account_id,kind,reference) DO NOTHING;
 UPDATE app.delivery_outbox SET payload=jsonb_set(payload,'{cursor}',to_jsonb(recipient)),attempts=0 WHERE id=job_id;RETURN false;
END $$;
CREATE FUNCTION app.personal_realtime_maintenance() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN
 DELETE FROM app.delivery_outbox WHERE id IN(SELECT o.id FROM app.delivery_outbox o WHERE (o.topic='push' AND NOT EXISTS(SELECT 1 FROM app.notifications n WHERE n.id=o.payload->>'notification_id') OR o.topic='notification_fanout' AND o.created_at<clock_timestamp()-interval '30 days') AND (o.state<>'running' OR o.lease_until<clock_timestamp()) ORDER BY o.created_at LIMIT 100);
 DELETE FROM app.ws_connections WHERE id IN(SELECT id FROM app.ws_connections WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
 DELETE FROM app.notifications WHERE id IN(SELECT id FROM app.notifications WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 100);
END $$;
REVOKE ALL ON FUNCTION app.queue_package_notification(),app.notify_entitlement(),app.notification_fanout_step(text,text),app.personal_realtime_maintenance() FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN EXECUTE format('GRANT EXECUTE ON FUNCTION app.notification_fanout_step(text,text),app.personal_realtime_maintenance() TO %I',r);END $$;
CREATE INDEX package_notification_recipients ON app.package_entitlements(package_id,account_id);
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic='notification_fanout') OR EXISTS(SELECT 1 FROM app.ws_connections) OR EXISTS(SELECT 1 FROM app.notifications) THEN RAISE EXCEPTION 'personal realtime rollback requires reviewed retained-data recovery';END IF;END $$;
DROP TRIGGER package_update_notification ON app.package_catalog;
DROP TRIGGER package_visual_notification ON app.package_visual_heads;
DROP TRIGGER entitlement_notification ON app.package_entitlements;
DROP TRIGGER revocation_notification ON app.package_revocations;
DROP FUNCTION app.queue_package_notification(),app.notify_entitlement(),app.notification_fanout_step(text,text),app.personal_realtime_maintenance();
DROP INDEX app.package_notification_recipients;
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment'));
DROP TRIGGER notify_withdrawal_event ON app.wallet_withdrawal_events;
DROP TRIGGER notify_package_operation ON app.package_grant_operations;
DROP TRIGGER notification_delivery ON app.notifications;
DROP TRIGGER notification_order ON app.notifications;
DROP FUNCTION app.notification_before_insert(),app.notification_after_insert(),app.notify_package_operation(),app.notify_withdrawal_event();
DROP TABLE app.ws_connections;
DROP INDEX app.notification_sequence,app.notification_inbox_order,app.notification_unread,app.notification_expiry;
ALTER TABLE app.notifications DROP COLUMN sequence,DROP COLUMN version,DROP COLUMN payload,DROP COLUMN read_at,DROP COLUMN expires_at;
DROP SEQUENCE app.notification_order_seq;
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement'));
-- +goose StatementEnd
