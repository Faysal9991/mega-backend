-- name: LockSocial :exec
SELECT pg_advisory_xact_lock(hashtextextended('social-account:'||sqlc.arg(account_id)::text,0));
-- name: Privacy :one
SELECT coalesce((SELECT friend_requests FROM app.social_privacy v WHERE v.account_id=$1),'nobody')::text AS friend_requests,coalesce((SELECT presence FROM app.social_privacy v WHERE v.account_id=$1),'nobody')::text AS presence;
-- name: PutPrivacy :exec
INSERT INTO app.social_privacy(account_id,friend_requests,presence) VALUES($1,$2,$3) ON CONFLICT(account_id) DO UPDATE SET friend_requests=excluded.friend_requests,presence=excluded.presence;
-- name: Pair :one
SELECT request_id,requester,state FROM app.social_pairs WHERE low_id=$1 AND high_id=$2;
-- name: PutPair :exec
INSERT INTO app.social_pairs(low_id,high_id,request_id,requester,state) VALUES($1,$2,$3,$4,$5) ON CONFLICT(low_id,high_id) DO UPDATE SET request_id=excluded.request_id,requester=excluded.requester,state=excluded.state;
-- name: Blocked :one
SELECT EXISTS(SELECT 1 FROM app.social_edges b WHERE b.owner_id=$1 AND b.peer_id=$2 AND kind='block') OR EXISTS(SELECT 1 FROM app.social_edges b WHERE b.owner_id=$2 AND b.peer_id=$1 AND kind='block') AS blocked;
-- name: Edge :one
SELECT EXISTS(SELECT 1 FROM app.social_edges WHERE owner_id=$1 AND kind=$2 AND peer_id=$3);
-- name: AddEdge :exec
INSERT INTO app.social_edges(owner_id,kind,peer_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING;
-- name: DeleteEdge :exec
DELETE FROM app.social_edges WHERE owner_id=$1 AND kind=$2 AND peer_id=$3;
-- name: DeletePairEdges :exec
DELETE FROM app.social_edges WHERE ((owner_id=$1 AND peer_id=$2) OR (owner_id=$2 AND peer_id=$1)) AND kind=ANY(sqlc.arg(kinds)::text[]);
-- name: History :exec
INSERT INTO app.social_block_history(id,actor_id,target_id,blocked) VALUES($1,$2,$3,$4);
-- name: Command :one
SELECT fingerprint,result FROM app.social_commands WHERE actor_id=$1 AND key=$2;
-- name: SaveCommand :exec
INSERT INTO app.social_commands(actor_id,key,fingerprint,result) VALUES($1,$2,$3,sqlc.arg(result)::text::jsonb);
-- name: Notify :exec
INSERT INTO app.notifications(id,account_id,kind,reference,payload) VALUES($1,$2,$3,$4,jsonb_build_object('actor_id',sqlc.arg(actor_id)::text,'request_id',sqlc.arg(request_id)::text)) ON CONFLICT(account_id,kind,reference) DO NOTHING;
-- name: SuppressNotifications :exec
SELECT app.social_suppress_notifications(sqlc.arg(actor)::text,sqlc.arg(target)::text);
-- name: Counts :one
SELECT coalesce((SELECT followers FROM app.social_counts c WHERE c.account_id=$1),0)::bigint AS followers,coalesce((SELECT following FROM app.social_counts c WHERE c.account_id=$1),0)::bigint AS following;
-- name: List :many
SELECT e.peer_id AS account_id,coalesce(p.request_id,'')::text AS request_id
FROM app.social_edges e JOIN app.identity_accounts a ON a.id=e.peer_id
LEFT JOIN app.social_pairs p ON p.low_id=least(e.owner_id,e.peer_id) AND p.high_id=greatest(e.owner_id,e.peer_id) AND e.kind IN('incoming','outgoing')
WHERE e.owner_id=sqlc.arg(actor)::text AND e.kind=sqlc.arg(kind)::text AND e.peer_id>sqlc.arg(cursor)::text
AND (e.kind='block' OR (a.status='active' AND NOT EXISTS(SELECT 1 FROM app.social_edges b WHERE b.owner_id=e.owner_id AND b.peer_id=e.peer_id AND b.kind='block') AND NOT EXISTS(SELECT 1 FROM app.social_edges b WHERE b.owner_id=e.peer_id AND b.peer_id=e.owner_id AND b.kind='block')))
AND (NOT sqlc.arg(online)::boolean OR (EXISTS(SELECT 1 FROM app.social_privacy v WHERE v.account_id=e.peer_id AND v.presence='friends') AND EXISTS(SELECT 1 FROM app.ws_connections c JOIN app.identity_sessions s ON s.id=c.session_id JOIN app.identity_installations i ON i.id=c.installation_id WHERE c.account_id=e.peer_id AND s.account_id=c.account_id AND s.installation_id=c.installation_id AND c.expires_at>clock_timestamp() AND NOT s.revoked AND s.access_hash=c.access_hash AND s.access_expires_at>clock_timestamp() AND s.expires_at>clock_timestamp() AND NOT i.restricted)))
ORDER BY e.peer_id LIMIT sqlc.arg(page_limit);
-- name: Ready :one
SELECT count(*)=6 AS ready FROM unnest(ARRAY['app.social_privacy','app.social_pairs','app.social_edges','app.social_counts','app.social_block_history','app.social_commands']) AS names(name) WHERE to_regclass(name) IS NOT NULL;
