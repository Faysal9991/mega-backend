-- +goose Up
-- +goose StatementBegin
INSERT INTO app.access_capabilities(action,package_safe) VALUES('room.comment.mute',false),('room.comment.delete',false);
CREATE TABLE app.live_comment_streams(room_id text PRIMARY KEY REFERENCES app.live_rooms(id),session_id text NOT NULL,revision bigint NOT NULL DEFAULT 0 CHECK(revision>=0));
CREATE TABLE app.live_room_comments(id text PRIMARY KEY,room_id text NOT NULL REFERENCES app.live_rooms(id),session_id text NOT NULL,sender_id text NOT NULL REFERENCES app.identity_accounts(id),body text NOT NULL CHECK(octet_length(body)<=1600),visuals jsonb NOT NULL CHECK(octet_length(visuals::text)<=2200),deleted boolean NOT NULL DEFAULT false,event_id text NOT NULL,sequence bigint NOT NULL CHECK(sequence>0),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),updated_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE TABLE app.live_comment_mutes(room_id text NOT NULL REFERENCES app.live_rooms(id),session_id text NOT NULL,account_id text NOT NULL REFERENCES app.identity_accounts(id),PRIMARY KEY(room_id,session_id,account_id));
CREATE TABLE app.live_comment_events(id text PRIMARY KEY,room_id text NOT NULL REFERENCES app.live_rooms(id),session_id text NOT NULL,sequence bigint NOT NULL,kind text NOT NULL CHECK(kind IN('comment.created','comment.deleted','comment.muted','comment.unmuted')),sender_id text NOT NULL REFERENCES app.identity_accounts(id),comment_id text, target_id text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(room_id,session_id,sequence));
CREATE TABLE app.live_comment_commands(actor_id text NOT NULL REFERENCES app.identity_accounts(id),room_id text NOT NULL REFERENCES app.live_rooms(id),session_id text NOT NULL,key text NOT NULL CHECK(octet_length(key) BETWEEN 1 AND 64),fingerprint text NOT NULL,result jsonb NOT NULL CHECK(octet_length(result::text)<=4096),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(actor_id,room_id,session_id,key));
CREATE INDEX live_comment_history ON app.live_room_comments(room_id,session_id,sequence);
CREATE INDEX live_comment_event_expiry ON app.live_comment_events(room_id,created_at);
CREATE INDEX live_comment_row_expiry ON app.live_room_comments(room_id,updated_at);
CREATE INDEX live_comment_events_global_expiry ON app.live_comment_events(created_at);
CREATE INDEX live_comment_rows_global_expiry ON app.live_room_comments(updated_at);
CREATE INDEX live_comment_quota ON app.live_room_comments(sender_id,created_at DESC);
CREATE INDEX live_comment_commands_global_expiry ON app.live_comment_commands(created_at);
CREATE INDEX live_comment_command_expiry ON app.live_comment_commands(room_id,created_at);
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc','room_comment'));
CREATE INDEX delivery_comment_stream ON app.delivery_outbox(aggregate_id,state) WHERE topic='room_comment';
CREATE INDEX delivery_comment_expiry ON app.delivery_outbox(created_at) WHERE topic='room_comment';
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON app.live_comment_streams,app.live_room_comments,app.live_comment_mutes,app.live_comment_events,app.live_comment_commands TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.live_room_comments) OR EXISTS(SELECT 1 FROM app.live_comment_events) OR EXISTS(SELECT 1 FROM app.live_comment_commands) OR EXISTS(SELECT 1 FROM app.live_comment_mutes) OR EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic='room_comment') OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission IN('room.comment.mute','room.comment.delete')) OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action IN('room.comment.mute','room.comment.delete')) OR EXISTS(SELECT 1 FROM app.access_policy_versions WHERE roles::text LIKE '%room.comment.%') THEN RAISE EXCEPTION 'comment rollback requires reviewed retained-data recovery';END IF;END $$;
DROP INDEX app.delivery_comment_stream,app.delivery_comment_expiry;
DROP TABLE app.live_comment_commands,app.live_comment_events,app.live_comment_mutes,app.live_room_comments,app.live_comment_streams;
DELETE FROM app.access_capabilities WHERE action IN('room.comment.mute','room.comment.delete');
ALTER TABLE app.delivery_outbox DROP CONSTRAINT delivery_outbox_topic_check;
ALTER TABLE app.delivery_outbox ADD CONSTRAINT delivery_outbox_topic_check CHECK(topic IN('gift','push','media_gc'));
-- +goose StatementEnd
