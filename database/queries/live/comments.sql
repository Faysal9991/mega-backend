-- name: CommentRoomLock :exec
SELECT id FROM app.live_rooms WHERE id=$1 FOR UPDATE;
-- name: CommentSequence :one
INSERT INTO app.live_comment_streams(room_id,session_id,revision) VALUES($1,$2,1) ON CONFLICT(room_id) DO UPDATE SET revision=live_comment_streams.revision+1 WHERE live_comment_streams.session_id=EXCLUDED.session_id RETURNING revision;
-- name: CommentExisting :one
SELECT fingerprint,result FROM app.live_comment_commands WHERE actor_id=$1 AND room_id=$2 AND session_id=$3 AND key=$4;
-- name: SaveCommentCommand :exec
INSERT INTO app.live_comment_commands(actor_id,room_id,session_id,key,fingerprint,result) VALUES($1,$2,$3,$4,$5,sqlc.arg(result)::text::jsonb);
-- name: CommentMuted :one
SELECT EXISTS(SELECT 1 FROM app.live_comment_mutes WHERE room_id=$1 AND session_id=$2 AND account_id=$3);
-- name: SetCommentMute :exec
INSERT INTO app.live_comment_mutes(room_id,session_id,account_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING;
-- name: ClearCommentMute :exec
DELETE FROM app.live_comment_mutes WHERE room_id=$1 AND session_id=$2 AND account_id=$3;
-- name: InsertComment :exec
INSERT INTO app.live_room_comments(id,room_id,session_id,sender_id,body,visuals,event_id,sequence) VALUES($1,$2,$3,$4,$5,sqlc.arg(visuals)::text::jsonb,$6,$7);
-- name: Comment :one
SELECT * FROM app.live_room_comments WHERE id=$1 AND room_id=$2 AND session_id=$3;
-- name: DeleteComment :exec
UPDATE app.live_room_comments SET deleted=true,body='',visuals='[]',event_id=$2,sequence=$3,updated_at=statement_timestamp() WHERE id=$1;
-- name: CommentEvent :exec
INSERT INTO app.live_comment_events(id,room_id,session_id,sequence,kind,sender_id,comment_id,target_id) VALUES($1,$2,$3,$4,$5,$6,sqlc.narg(comment_id),$7);
-- name: CommentHistory :many
SELECT * FROM app.live_comment_events WHERE room_id=$1 AND session_id=$2 AND sequence>$3 AND kind IN('comment.created','comment.deleted') AND created_at>statement_timestamp()-interval '24 hours' ORDER BY sequence LIMIT sqlc.arg(page_limit);
-- name: CommentQuota :one
SELECT (SELECT count(*) FROM app.live_comment_commands quota WHERE quota.room_id=sqlc.arg(room_id))::bigint AS room_count,
(SELECT count(*) FROM app.live_room_comments quota WHERE quota.sender_id=sqlc.arg(actor_id) AND created_at>statement_timestamp()-interval '1 minute')::bigint AS actor_count,
(SELECT count(*) FROM app.live_room_comments quota WHERE quota.sender_id=sqlc.arg(actor_id) AND quota.room_id=sqlc.arg(room_id) AND created_at>statement_timestamp()-interval '10 seconds')::bigint AS burst_count,
EXISTS(SELECT 1 FROM app.live_room_comments quota WHERE quota.sender_id=sqlc.arg(actor_id) AND quota.room_id=sqlc.arg(room_id) AND quota.body=sqlc.arg(body) AND created_at>statement_timestamp()-interval '2 seconds') AS duplicate;
-- name: CommentPruneCommands :exec
DELETE FROM app.live_comment_commands WHERE room_id=$1 AND created_at<statement_timestamp()-interval '24 hours';

-- name: CommentEventByID :one
SELECT * FROM app.live_comment_events WHERE id=$1;
-- name: CommentPruneEvents :exec
DELETE FROM app.live_comment_events WHERE room_id=$1 AND created_at<statement_timestamp()-interval '24 hours';
-- name: CommentPruneRows :exec
DELETE FROM app.live_room_comments WHERE room_id=$1 AND updated_at<statement_timestamp()-interval '24 hours';
-- name: CommentsByIDs :many
SELECT * FROM app.live_room_comments WHERE id=ANY($1::text[]);

-- name: CommentRoomCount :one
SELECT count(*) FROM app.live_room_comments WHERE room_id=$1;
-- name: CommentMuteCount :one
SELECT count(*) FROM app.live_comment_mutes WHERE room_id=$1;
-- name: CommentMaintenanceEvents :exec
DELETE FROM app.live_comment_events WHERE id IN(SELECT id FROM app.live_comment_events WHERE created_at<statement_timestamp()-interval '24 hours' ORDER BY created_at LIMIT 1000);
-- name: CommentMaintenanceRows :exec
DELETE FROM app.live_room_comments WHERE id IN(SELECT id FROM app.live_room_comments WHERE updated_at<statement_timestamp()-interval '24 hours' ORDER BY updated_at LIMIT 1000);
-- name: CommentMaintenanceCommands :exec
DELETE FROM app.live_comment_commands WHERE (actor_id,room_id,session_id,key) IN(SELECT actor_id,room_id,session_id,key FROM app.live_comment_commands WHERE created_at<statement_timestamp()-interval '24 hours' ORDER BY created_at LIMIT 1000);
-- name: CommentMaintenanceMutes :exec
DELETE FROM app.live_comment_mutes WHERE room_id IN(SELECT room_id FROM app.live_comment_streams s JOIN app.live_rooms r ON r.id=s.room_id WHERE r.state='closed' ORDER BY r.id LIMIT 100);
