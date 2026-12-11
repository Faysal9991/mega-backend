-- name: LockSession :one
SELECT least(access_expires_at,expires_at)::timestamptz AS expiry FROM app.identity_sessions WHERE id=$1 AND access_hash=$2 AND installation_id=$3 AND NOT revoked AND access_expires_at>clock_timestamp() AND expires_at>clock_timestamp() FOR SHARE;
-- name: LockConnections :exec
SELECT pg_advisory_xact_lock(hashtextextended('personal-connections:'||sqlc.arg(account_id)::text,0));
-- name: ConnectionCount :one
SELECT count(*) AS total,count(*) FILTER(WHERE installation_id=$2)::bigint AS installation FROM app.ws_connections WHERE account_id=$1 AND expires_at>clock_timestamp();
-- name: OpenConnection :exec
INSERT INTO app.ws_connections(id,account_id,installation_id,session_id,access_hash,instance_id,expires_at) VALUES($1,$2,$3,$4,$5,$6,least(sqlc.arg(expiry)::timestamptz,clock_timestamp()+interval '45 seconds'));
-- name: CloseConnection :exec
DELETE FROM app.ws_connections WHERE id=$1;
-- name: TouchConnection :execrows
UPDATE app.ws_connections SET expires_at=least(sqlc.arg(expiry)::timestamptz,clock_timestamp()+interval '45 seconds') WHERE id=$1 AND account_id=$2 AND access_hash=$3 AND expires_at>clock_timestamp();
-- name: Cursor :one
SELECT sequence FROM app.notifications WHERE id=$1 AND account_id=$2 AND expires_at>clock_timestamp() AND (kind<>'scheduled_event' OR app.event_notification_visible(account_id,payload)) AND (kind<>'feed_event' OR app.feed_notification_visible(account_id,payload)) AND (kind NOT IN('call_event','call_billing') OR app.private_call_visible(account_id,payload->>'call_id')) AND (kind<>'messenger_event' OR app.messenger_visible(account_id,payload->>'conversation_id'));
-- name: Inbox :many
SELECT n.id,n.sequence,n.version,n.kind,n.reference,n.payload,n.created_at,n.read_at,coalesce(a.template,'')::text AS template FROM app.notifications n LEFT JOIN app.delivery_announcements a ON a.id=n.reference WHERE n.account_id=$1 AND n.sequence>sqlc.arg(after_sequence)::bigint AND n.expires_at>clock_timestamp() AND (n.kind<>'scheduled_event' OR app.event_notification_visible(n.account_id,n.payload)) AND (n.kind<>'feed_event' OR app.feed_notification_visible(n.account_id,n.payload)) AND (n.kind NOT IN('call_event','call_billing') OR app.private_call_visible(n.account_id,n.payload->>'call_id')) AND (n.kind<>'messenger_event' OR app.messenger_visible(n.account_id,n.payload->>'conversation_id')) ORDER BY n.sequence LIMIT $2;
-- name: Unread :one
SELECT count(*) FROM app.notifications WHERE account_id=$1 AND read_at IS NULL AND expires_at>clock_timestamp() AND (kind<>'scheduled_event' OR app.event_notification_visible(account_id,payload)) AND (kind<>'feed_event' OR app.feed_notification_visible(account_id,payload)) AND (kind NOT IN('call_event','call_billing') OR app.private_call_visible(account_id,payload->>'call_id')) AND (kind<>'messenger_event' OR app.messenger_visible(account_id,payload->>'conversation_id'));
-- name: Acknowledge :execrows
UPDATE app.notifications SET read_at=coalesce(read_at,clock_timestamp()) WHERE id=$1 AND account_id=$2 AND expires_at>clock_timestamp() AND (kind<>'scheduled_event' OR app.event_notification_visible(account_id,payload)) AND (kind<>'feed_event' OR app.feed_notification_visible(account_id,payload)) AND (kind NOT IN('call_event','call_billing') OR app.private_call_visible(account_id,payload->>'call_id')) AND (kind<>'messenger_event' OR app.messenger_visible(account_id,payload->>'conversation_id'));
-- name: OwnPresence :one
SELECT count(*) FROM app.ws_connections c JOIN app.identity_sessions s ON s.id=c.session_id JOIN app.identity_installations i ON i.id=c.installation_id WHERE c.account_id=$1 AND c.expires_at>clock_timestamp() AND NOT s.revoked AND s.access_hash=c.access_hash AND s.access_expires_at>clock_timestamp() AND s.expires_at>clock_timestamp() AND NOT i.restricted;
