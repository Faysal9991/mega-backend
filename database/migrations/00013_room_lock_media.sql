-- +goose Up
INSERT INTO app.access_capabilities(action,package_safe) VALUES('room.lock',false),('room.unlock',false);
ALTER TABLE app.live_operations DROP CONSTRAINT live_operations_kind_check;
ALTER TABLE app.live_operations ADD CONSTRAINT live_operations_kind_check CHECK(kind IN ('create','close','participant','remove'));
ALTER TABLE app.live_rooms ADD COLUMN locked boolean NOT NULL DEFAULT false,
 ADD COLUMN lock_actor_id text REFERENCES app.identity_accounts(id),
 ADD COLUMN lock_changed_at timestamptz, ADD COLUMN lock_revision bigint NOT NULL DEFAULT 0 CHECK(lock_revision>=0);
-- Admission is grandfathered by immutable provider connection SID, not by an
-- unconnected business membership or an already issued bearer token.
CREATE TABLE app.live_lock_admissions (
 room_id text NOT NULL REFERENCES app.live_rooms(id), revision bigint NOT NULL,
 participant_sid text NOT NULL REFERENCES app.live_presence(participant_sid),
 PRIMARY KEY(room_id,revision,participant_sid)
);
CREATE TABLE app.live_media_epoch(singleton boolean PRIMARY KEY CHECK(singleton),started_at timestamptz NOT NULL DEFAULT clock_timestamp());
INSERT INTO app.live_media_epoch(singleton) VALUES(true);
CREATE TABLE app.live_media_observations (
 id text PRIMARY KEY, participant_sid text NOT NULL REFERENCES app.live_presence(participant_sid),
 association_id text NOT NULL REFERENCES app.agency_host_associations(id), policy_id text NOT NULL,
 observed_at timestamptz NOT NULL, signature text NOT NULL CHECK(octet_length(signature)<=8192),
 violation_since timestamptz, enforced boolean NOT NULL,
 UNIQUE(participant_sid,observed_at)
);
CREATE INDEX live_media_observation_latest ON app.live_media_observations(participant_sid,observed_at DESC);
CREATE TABLE app.live_media_intervals (
 id text PRIMARY KEY, participant_sid text NOT NULL REFERENCES app.live_presence(participant_sid),
 association_id text NOT NULL REFERENCES app.agency_host_associations(id), policy_id text NOT NULL,
 started_at timestamptz NOT NULL, ended_at timestamptz NOT NULL,
 CHECK(ended_at>started_at AND ended_at<=started_at+interval '30 seconds'),
 UNIQUE(participant_sid,started_at,ended_at)
);
CREATE INDEX live_media_interval_presence ON app.live_media_intervals(participant_sid,ended_at,started_at);
CREATE INDEX live_media_event_window ON app.live_events(participant_sid,provider_at) WHERE event_type IN ('track_published','track_unpublished','track_muted','track_unmuted','participant_left');
-- +goose StatementBegin
DO $$ DECLARE r text:=current_database()||'_app'; BEGIN
 EXECUTE format('GRANT SELECT,INSERT ON app.live_lock_admissions,app.live_media_observations,app.live_media_intervals TO %I',r);
 EXECUTE format('GRANT SELECT ON app.live_media_epoch TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM app.live_operations WHERE kind='remove') OR EXISTS(SELECT 1 FROM app.live_rooms WHERE lock_revision>0) OR EXISTS(SELECT 1 FROM app.live_media_observations) OR EXISTS(SELECT 1 FROM app.live_media_intervals) OR EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission IN ('room.lock','room.unlock')) OR EXISTS(SELECT 1 FROM app.access_overrides WHERE action IN ('room.lock','room.unlock')) OR EXISTS(SELECT 1 FROM app.live_policies WHERE config ? 'safety') THEN RAISE EXCEPTION 'room lock/media rollback requires reviewed retained-data recovery'; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE app.live_operations DROP CONSTRAINT live_operations_kind_check;
ALTER TABLE app.live_operations ADD CONSTRAINT live_operations_kind_check CHECK(kind IN ('create','close','participant'));
DROP INDEX app.live_media_event_window;
DROP TABLE app.live_media_intervals,app.live_media_observations,app.live_media_epoch,app.live_lock_admissions;
ALTER TABLE app.live_rooms DROP COLUMN locked,DROP COLUMN lock_actor_id,DROP COLUMN lock_changed_at,DROP COLUMN lock_revision;
DELETE FROM app.access_capabilities WHERE action IN ('room.lock','room.unlock');
