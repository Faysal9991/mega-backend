-- name: Ready :one
SELECT count(*)=1 AS ready FROM unnest(ARRAY['app.private_calls']) AS names(name) WHERE to_regclass(name) IS NOT NULL;
-- name: Clock :one
SELECT clock_timestamp()::timestamptz;
-- name: Discover :one
SELECT CASE WHEN caller_id=sqlc.arg(actor)::text THEN callee_id ELSE caller_id END::text AS peer FROM app.private_calls WHERE id=$1 AND sqlc.arg(actor)::text IN(caller_id,callee_id);
-- name: Call :one
SELECT * FROM app.private_calls WHERE id=$1;
-- name: Conversation :one
SELECT CASE WHEN low_id=sqlc.arg(actor)::text THEN high_id ELSE low_id END::text AS peer FROM app.messenger_conversations WHERE id=$1 AND sqlc.arg(actor)::text IN(low_id,high_id);
-- name: Allowed :one
SELECT app.messenger_visible($1,$2);
-- name: Slot :one
SELECT call_id FROM app.private_call_slots WHERE account_id=$1;
-- name: AddCall :one
INSERT INTO app.private_calls(id,conversation_id,caller_id,callee_id,call_type,state,deadline,ended_at,reason,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,sqlc.narg(ended_at),$8,sqlc.arg(created_at)::timestamptz) RETURNING *;
-- name: SaveCall :exec
UPDATE app.private_calls SET state=$2,revision=$3,epoch=$4,evidence_version=$5,accepted_at=sqlc.narg(accepted_at),media_connected_at=sqlc.narg(media_connected_at),ended_at=sqlc.narg(ended_at),reason=$6,deadline=$7,next_recovery_at=$8,duration_ms=$9,cleanup_pending=$10,last_observed_at=sqlc.narg(last_observed_at),segment_started_at=sqlc.narg(segment_started_at) WHERE id=$1;
-- name: AddSlot :exec
INSERT INTO app.private_call_slots(account_id,call_id) VALUES($1,$2);
-- name: ReleaseSlots :exec
DELETE FROM app.private_call_slots WHERE call_id=$1;
-- name: AddMember :exec
INSERT INTO app.private_call_members(call_id,account_id,installation_id,session_id,identity) VALUES($1,$2,NULLIF(sqlc.arg(installation)::text,''),NULLIF(sqlc.arg(session)::text,''),$3);
-- name: Members :many
SELECT * FROM app.private_call_members WHERE call_id=$1 ORDER BY account_id;
-- name: SaveMember :exec
UPDATE app.private_call_members SET installation_id=sqlc.narg(installation_id),session_id=sqlc.narg(session_id),identity=$3,participant_sid=$4,joined_at=sqlc.narg(joined_at),left_at=sqlc.narg(left_at),last_provider_at=sqlc.narg(last_provider_at) WHERE call_id=$1 AND account_id=$2;
-- name: SessionActive :one
SELECT EXISTS(SELECT 1 FROM app.identity_sessions s JOIN app.identity_installations i ON i.id=s.installation_id JOIN app.identity_accounts a ON a.id=s.account_id WHERE s.id=$1 AND s.account_id=$2 AND s.installation_id=$3 AND NOT s.revoked AND s.expires_at>clock_timestamp() AND s.access_expires_at>clock_timestamp() AND NOT i.restricted AND a.status='active');
-- name: AddHistory :exec
INSERT INTO app.private_call_history(account_id,call_id,created_at) VALUES($1,$2,$3);
-- name: History :many
SELECT c.* FROM app.private_call_history h JOIN app.private_calls c ON c.id=h.call_id WHERE h.account_id=sqlc.arg(actor)::text AND app.private_call_visible(h.account_id,c.id) AND (h.created_at,h.call_id)<(sqlc.arg(before_time)::timestamptz,sqlc.arg(before_id)::text) ORDER BY h.created_at DESC,h.call_id DESC LIMIT sqlc.arg(page_limit);
-- name: Command :one
SELECT fingerprint,result FROM app.private_call_commands WHERE actor_id=$1 AND key=$2;
-- name: SaveCommand :exec
INSERT INTO app.private_call_commands(actor_id,key,fingerprint,result) VALUES($1,$2,$3,sqlc.arg(result)::text::jsonb);
-- name: AddRoom :exec
INSERT INTO app.private_call_rooms(call_id,epoch,room_name,reap_until) VALUES($1,$2,$3,$4);
-- name: Room :one
SELECT * FROM app.private_call_rooms WHERE call_id=$1 AND epoch=$2;
-- name: RoomByName :one
SELECT * FROM app.private_call_rooms WHERE room_name=$1;
-- name: Rooms :many
SELECT * FROM app.private_call_rooms WHERE call_id=$1 ORDER BY epoch LIMIT 16;
-- name: SaveRoom :exec
UPDATE app.private_call_rooms SET provider_sid=$3,ready=$4,closed=$5,reap_until=$6,last_token_expires_at=sqlc.narg(last_token_expires_at) WHERE call_id=$1 AND epoch=$2;
-- name: AddEvent :exec
INSERT INTO app.private_call_events(id,call_id,revision,state,reason,source) VALUES($1,$2,$3,$4,$5,$6);
-- name: Notify :exec
INSERT INTO app.notifications(id,account_id,kind,reference,payload) VALUES($1,$2,'call_event',$3,jsonb_build_object('call_id',sqlc.arg(call_id)::text,'actor_id',sqlc.arg(actor)::text,'state',sqlc.arg(state)::text,'revision',sqlc.arg(revision)::bigint));
-- name: AddSegment :exec
INSERT INTO app.private_call_segments(call_id,segment,epoch,started_at) VALUES($1,$2,$3,$4);
-- name: CloseSegment :one
WITH closed AS(UPDATE app.private_call_segments SET ended_at=greatest(started_at,sqlc.arg(ended_at)::timestamptz) WHERE call_id=$1 AND ended_at IS NULL RETURNING greatest(started_at,sqlc.arg(ended_at)::timestamptz)-started_at AS span)
SELECT coalesce(sum(extract(epoch FROM span)*1000)::bigint,0)::bigint AS duration FROM closed;
-- name: Duration :one
SELECT coalesce(sum(greatest(0,extract(epoch FROM ended_at-started_at)*1000))::bigint,0)::bigint AS duration FROM app.private_call_segments WHERE call_id=$1 AND ended_at IS NOT NULL;
-- name: Evidence :one
SELECT fingerprint FROM app.private_call_evidence WHERE event_id=$1;
-- name: AddEvidence :exec
INSERT INTO app.private_call_evidence(event_id,call_id,epoch,fingerprint,event_type,room_sid,identity,participant_sid,provider_at,disposition) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10);
-- name: Due :one
SELECT id FROM app.private_calls WHERE next_recovery_at<=clock_timestamp() ORDER BY next_recovery_at,id LIMIT 1;
-- name: JobLease :one
SELECT EXISTS(SELECT 1 FROM app.delivery_outbox WHERE id=$1 AND topic='private_call' AND state='running' AND lease_id=$2 AND lease_until>clock_timestamp());
-- name: Report :exec
INSERT INTO app.private_call_reports(id,call_id,actor_id,reason) VALUES($1,$2,$3,$4);

-- name: SessionWindow :one
SELECT least(access_expires_at,expires_at)::timestamptz AS expiry FROM app.identity_sessions WHERE id=$1 AND account_id=$2 AND installation_id=$3 AND NOT revoked AND expires_at>clock_timestamp() AND access_expires_at>clock_timestamp();
