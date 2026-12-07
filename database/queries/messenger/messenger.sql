-- name: Ready :one
SELECT to_regclass('app.messenger_messages') IS NOT NULL AND to_regclass('app.messenger_reports') IS NOT NULL AS ready;
-- name: Discover :one
SELECT CASE WHEN low_id=sqlc.arg(actor)::text THEN high_id ELSE low_id END::text AS peer FROM app.messenger_conversations WHERE id=sqlc.arg(id)::text AND sqlc.arg(actor)::text IN(low_id,high_id);
-- name: Conversation :one
SELECT id,low_id,high_id,next_seq,revision,activity FROM app.messenger_conversations WHERE id=$1 AND $2::text IN(low_id,high_id);
-- name: Open :one
INSERT INTO app.messenger_conversations(id,low_id,high_id) VALUES($1,least(sqlc.arg(actor)::text,sqlc.arg(peer)::text),greatest(sqlc.arg(actor)::text,sqlc.arg(peer)::text)) ON CONFLICT(low_id,high_id) DO UPDATE SET low_id=excluded.low_id RETURNING id,low_id,high_id,next_seq,revision,activity;
-- name: AddMembers :exec
INSERT INTO app.messenger_members(conversation_id,account_id,activity) SELECT c.id,c.low_id,c.activity FROM app.messenger_conversations c WHERE c.id=$1 UNION ALL SELECT c.id,c.high_id,c.activity FROM app.messenger_conversations c WHERE c.id=$1 ON CONFLICT DO NOTHING;
-- name: Allowed :one
SELECT app.messenger_visible($1,$2);
-- name: Command :one
SELECT fingerprint,result FROM app.messenger_commands WHERE actor_id=$1 AND key=$2;
-- name: SaveCommand :exec
INSERT INTO app.messenger_commands(actor_id,key,fingerprint,result) VALUES($1,$2,$3,sqlc.arg(result)::text::jsonb);
-- name: AllocateMessage :one
UPDATE app.messenger_conversations SET next_seq=next_seq+1 WHERE id=$1 RETURNING next_seq;
-- name: AddMessage :one
INSERT INTO app.messenger_messages(id,conversation_id,seq,sender_id,body,asset_id,reply_id) VALUES($1,$2,$3,$4,$5,NULLIF(sqlc.arg(asset)::text,''),NULLIF(sqlc.arg(reply)::text,'')) RETURNING id,created_at;
-- name: Message :one
SELECT m.* FROM app.messenger_messages m WHERE m.conversation_id=$1 AND m.id=$2 AND (sqlc.arg(show_hidden)::boolean OR NOT EXISTS(SELECT 1 FROM app.messenger_hidden h WHERE h.conversation_id=m.conversation_id AND h.message_id=m.id AND h.account_id=sqlc.arg(actor)::text));
-- name: History :many
SELECT m.id,m.seq,m.sender_id,m.body,coalesce(m.asset_id,'')::text AS asset_id,coalesce(m.reply_id,'')::text AS reply_id,m.revision,m.deleted,m.created_at,m.edited_at,m.deleted_at,m.delivered_at,m.seen_at,
CASE WHEN m.deleted THEN '[]' ELSE coalesce((SELECT jsonb_agg(jsonb_build_object('account_id',r.actor_id,'emoji',r.emoji) ORDER BY r.actor_id) FROM app.messenger_reactions r WHERE r.message_id=m.id),'[]'::jsonb)::text END AS reactions
FROM app.messenger_messages m WHERE m.conversation_id=sqlc.arg(conversation)::text AND m.seq<sqlc.arg(before_seq)::bigint AND NOT EXISTS(SELECT 1 FROM app.messenger_hidden h WHERE h.conversation_id=m.conversation_id AND h.message_id=m.id AND h.account_id=sqlc.arg(actor)::text) ORDER BY m.seq DESC LIMIT sqlc.arg(page_limit);
-- name: Conversations :many
SELECT c.id,CASE WHEN c.low_id=sqlc.arg(actor)::text THEN c.high_id ELSE c.low_id END::text AS peer_id,u.activity,u.unread,u.delivered_seq,u.seen_seq,coalesce(last.body,'')::text AS preview,coalesce(last.deleted,false)::boolean AS deleted,coalesce(last.seq,0)::bigint AS last_seq
FROM app.messenger_members u JOIN app.messenger_conversations c ON c.id=u.conversation_id
LEFT JOIN LATERAL(SELECT CASE WHEN m.deleted THEN '' ELSE left(m.body,80) END AS body,m.deleted,m.seq FROM app.messenger_messages m WHERE m.conversation_id=c.id AND NOT EXISTS(SELECT 1 FROM app.messenger_hidden h WHERE h.conversation_id=m.conversation_id AND h.message_id=m.id AND h.account_id=u.account_id) ORDER BY m.seq DESC LIMIT 1)last ON true
WHERE u.account_id=sqlc.arg(actor)::text AND app.messenger_visible(u.account_id,c.id) AND (u.activity,c.id)<(sqlc.arg(before_activity)::bigint,sqlc.arg(before_id)::text) ORDER BY u.activity DESC,c.id DESC LIMIT sqlc.arg(page_limit);
-- name: Member :one
SELECT unread,delivered_seq,seen_seq,delivered_at,seen_at FROM app.messenger_members WHERE conversation_id=$1 AND account_id=$2;
-- name: Pending :exec
INSERT INTO app.messenger_pending(conversation_id,recipient,seq) VALUES($1,$2,$3);
-- name: IncrementUnread :exec
UPDATE app.messenger_members SET unread=unread+1 WHERE conversation_id=$1 AND account_id=$2;
-- name: ClearPending :exec
WITH gone AS(DELETE FROM app.messenger_pending WHERE conversation_id=$1 AND recipient=$2 AND seq<=sqlc.arg(through_seq)::bigint RETURNING seq)
UPDATE app.messenger_members u SET unread=u.unread-(SELECT count(*) FROM gone) WHERE u.conversation_id=$1 AND u.account_id=$2;
-- name: RemovePending :exec
WITH gone AS(DELETE FROM app.messenger_pending WHERE conversation_id=$1 AND seq=$2 AND (recipient=sqlc.arg(actor)::text OR sqlc.arg(everyone)::boolean) RETURNING recipient), totals AS(SELECT recipient,count(*) n FROM gone GROUP BY recipient)
UPDATE app.messenger_members u SET unread=u.unread-t.n FROM totals t WHERE u.conversation_id=$1 AND u.account_id=t.recipient;
-- name: ReceiptMessages :exec
UPDATE app.messenger_messages m SET delivered_at=coalesce(m.delivered_at,clock_timestamp()),seen_at=CASE WHEN sqlc.arg(seen)::boolean THEN coalesce(m.seen_at,clock_timestamp()) ELSE m.seen_at END
FROM app.messenger_pending p
WHERE p.conversation_id=sqlc.arg(conversation_id)::text AND p.recipient=sqlc.arg(actor)::text AND p.seq<=sqlc.arg(through_seq)::bigint AND m.conversation_id=p.conversation_id AND m.seq=p.seq AND m.sender_id<>sqlc.arg(actor)::text AND NOT m.deleted AND m.seen_at IS NULL AND NOT EXISTS(SELECT 1 FROM app.messenger_hidden h WHERE h.conversation_id=m.conversation_id AND h.message_id=m.id AND h.account_id=sqlc.arg(actor)::text);
-- name: ReceiptMarker :exec
UPDATE app.messenger_members SET delivered_at=CASE WHEN sqlc.arg(through_seq)::bigint>delivered_seq THEN clock_timestamp() ELSE delivered_at END,seen_at=CASE WHEN sqlc.arg(seen)::boolean AND sqlc.arg(through_seq)::bigint>seen_seq THEN clock_timestamp() ELSE seen_at END,delivered_seq=greatest(delivered_seq,sqlc.arg(through_seq)::bigint),seen_seq=CASE WHEN sqlc.arg(seen)::boolean THEN greatest(seen_seq,sqlc.arg(through_seq)::bigint) ELSE seen_seq END WHERE conversation_id=$1 AND account_id=$2;
-- name: DeviceMarker :exec
INSERT INTO app.messenger_devices(conversation_id,account_id,installation_id,delivered_seq,seen_seq) VALUES($1,$2,$3,sqlc.arg(through_seq)::bigint,CASE WHEN sqlc.arg(seen)::boolean THEN sqlc.arg(through_seq)::bigint ELSE 0::bigint END) ON CONFLICT(conversation_id,account_id,installation_id) DO UPDATE SET delivered_seq=greatest(app.messenger_devices.delivered_seq,excluded.delivered_seq),seen_seq=greatest(app.messenger_devices.seen_seq,excluded.seen_seq);
-- name: Hide :exec
INSERT INTO app.messenger_hidden(conversation_id,message_id,account_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING;
-- name: SaveEdit :exec
INSERT INTO app.messenger_edits(message_id,revision,body) SELECT id,revision,body FROM app.messenger_messages WHERE id=$1;
-- name: Edit :exec
UPDATE app.messenger_messages SET body=$2,revision=revision+1,edited_at=clock_timestamp() WHERE id=$1;
-- name: DeleteEveryone :exec
UPDATE app.messenger_messages SET body='',asset_id=NULL,reply_id=NULL,deleted=true,revision=revision+1,deleted_at=clock_timestamp() WHERE id=$1 AND NOT deleted;
-- name: Reaction :exec
INSERT INTO app.messenger_reactions(conversation_id,message_id,actor_id,emoji) VALUES($1,$2,$3,$4) ON CONFLICT(message_id,actor_id) DO UPDATE SET emoji=excluded.emoji;
-- name: RemoveReaction :exec
DELETE FROM app.messenger_reactions WHERE message_id=$1 AND actor_id=$2;
-- name: Event :one
UPDATE app.messenger_conversations SET revision=revision+1,activity=nextval('app.messenger_activity') WHERE id=$1 RETURNING revision,activity;
-- name: SaveEvent :exec
INSERT INTO app.messenger_events(id,conversation_id,revision,event_type,message_id,actor_id) VALUES($1,$2,$3,$4,NULLIF(sqlc.arg(message)::text,''),$5);
-- name: Activity :exec
UPDATE app.messenger_members SET activity=$2 WHERE conversation_id=$1;
-- name: Notify :exec
INSERT INTO app.notifications(id,account_id,kind,reference,payload) VALUES($1,$2,'messenger_event',$3,jsonb_build_object('actor_id',sqlc.arg(actor)::text,'conversation_id',sqlc.arg(conversation)::text,'event_id',$3::text,'event_type',sqlc.arg(event_type)::text));
-- name: Events :many
SELECT id,revision,event_type,coalesce(message_id,'')::text AS message_id,coalesce(call_id,'')::text AS call_id,actor_id,created_at FROM app.messenger_events WHERE conversation_id=$1 AND (event_type<>'message_hidden' OR actor_id=sqlc.arg(actor)::text) AND revision>sqlc.arg(after_revision)::bigint ORDER BY revision LIMIT sqlc.arg(page_limit);
-- name: Report :one
INSERT INTO app.messenger_reports(id,conversation_id,message_id,actor_id,reason) VALUES($1,$2,NULLIF(sqlc.arg(message)::text,''),$3,$4) RETURNING id;
-- name: Typing :exec
INSERT INTO app.messenger_typing(conversation_id,actor_id,expires_at) VALUES($1,$2,clock_timestamp()+make_interval(secs=>sqlc.arg(ttl)::integer)) ON CONFLICT(conversation_id,actor_id) DO UPDATE SET expires_at=excluded.expires_at;
-- name: StopTyping :exec
DELETE FROM app.messenger_typing WHERE conversation_id=$1 AND actor_id=$2;
-- name: TypingSnapshot :many
SELECT t.conversation_id,t.actor_id,t.expires_at FROM app.messenger_typing t JOIN app.messenger_members u ON u.conversation_id=t.conversation_id WHERE u.account_id=$1 AND t.actor_id<>$1 AND t.expires_at>clock_timestamp() AND app.messenger_visible($1,t.conversation_id) ORDER BY t.expires_at DESC,t.conversation_id LIMIT 8;
-- name: Presence :one
SELECT EXISTS(SELECT 1 FROM app.ws_connections c JOIN app.identity_sessions s ON s.id=c.session_id JOIN app.identity_installations i ON i.id=c.installation_id WHERE c.account_id=$1 AND c.expires_at>clock_timestamp() AND NOT s.revoked AND s.access_hash=c.access_hash AND s.expires_at>clock_timestamp() AND s.access_expires_at>clock_timestamp() AND NOT i.restricted) AS online,(SELECT last_seen_at FROM app.personal_last_seen WHERE account_id=$1) AS last_seen_at;
-- name: Attachment :one
SELECT id FROM app.delivery_assets WHERE id=$1 AND owner_id=$2 AND purpose='messenger_image' AND state='ready' AND public_url='' AND approved_key<>'';

-- name: RedactEdits :exec
UPDATE app.messenger_edits SET body='' WHERE message_id=$1;

-- name: SaveCallEvent :exec
INSERT INTO app.messenger_events(id,conversation_id,revision,event_type,actor_id,call_id) VALUES($1,$2,$3,'call_updated',$4,$5);
