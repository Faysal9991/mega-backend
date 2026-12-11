-- name: Ready :one
SELECT (to_regclass('app.effect_versions') IS NOT NULL)::boolean;
-- name: Catalog :one
SELECT c.id,c.current_version,c.enabled AS current_enabled,v.*,a.state AS asset_state,a.purpose,a.public_url,a.approved_key,a.processing_profile,a.duration_ms AS asset_duration,a.expires_at AS asset_expiry FROM app.effect_catalog c JOIN app.effect_versions v ON v.id=c.current_version JOIN app.delivery_assets a ON a.id=v.asset_id WHERE c.id=$1;
-- name: Version :one
SELECT c.id,c.current_version,c.enabled AS current_enabled,v.*,a.state AS asset_state,a.purpose,a.public_url,a.approved_key,a.processing_profile,a.duration_ms AS asset_duration,a.expires_at AS asset_expiry FROM app.effect_versions v JOIN app.effect_catalog c ON c.id=v.effect_id JOIN app.delivery_assets a ON a.id=v.asset_id WHERE v.id=$1;
-- name: List :many
SELECT c.id,jsonb_build_object('effect_id',c.id,'version_id',v.id,'name',v.name,'effect_type',v.effect_type,'enabled',c.enabled,'duration_ms',v.duration_ms,'priority',v.priority,'asset_id',v.asset_id,'format',v.format,'valid_until',v.valid_until)::jsonb AS document FROM app.effect_catalog c JOIN app.effect_versions v ON v.id=c.current_version WHERE c.id>$1 ORDER BY c.id LIMIT $2;
-- name: NewCatalog :exec
INSERT INTO app.effect_catalog(id) VALUES($1);
-- name: Asset :one
SELECT * FROM app.delivery_assets WHERE id=$1 FOR SHARE;
-- name: VersionAdd :exec
INSERT INTO app.effect_versions(id,effect_id,previous_id,name,effect_type,asset_id,format,duration_ms,priority,enabled,triggers,gift_id,valid_until,actor_id,reason) SELECT $1,$2,nullif(j->>'previous_version_id',''),j->>'name',j->>'effect_type',j->>'asset_id',j->>'format',(j->>'duration_ms')::integer,(j->>'priority')::integer,(j->>'enabled')::boolean,ARRAY(SELECT jsonb_array_elements_text(j->'triggers')),nullif(j->>'gift_id',''),(j->>'valid_until')::timestamptz,$3,j->>'reason' FROM (SELECT sqlc.arg(details)::text::jsonb AS j)d;
-- name: Point :exec
UPDATE app.effect_catalog SET current_version=$2,enabled=$3,gift_id=nullif(sqlc.arg(gift)::text,'') WHERE id=$1;
-- name: Clock :one
SELECT clock_timestamp()::timestamptz;
-- name: Rate :one
SELECT count(*)::integer AS recent,count(*) FILTER(WHERE expires_at>clock_timestamp())::integer AS active FROM app.room_effect_events WHERE room_id=$1 AND created_at>clock_timestamp()-interval '1 minute';
-- name: Pending :one
SELECT count(*)::integer FROM app.delivery_outbox o JOIN app.room_effect_events e ON e.id=o.aggregate_id WHERE o.topic='room_effect' AND o.state IN('pending','running') AND e.session_id=$1 AND e.expires_at>clock_timestamp();
-- name: Stream :one
INSERT INTO app.effect_streams(session_id,room_id,revision) VALUES($1,$2,1) ON CONFLICT(session_id) DO UPDATE SET revision=app.effect_streams.revision+1 WHERE app.effect_streams.room_id=EXCLUDED.room_id RETURNING revision;
-- name: AddEvent :exec
INSERT INTO app.room_effect_events(id,room_id,session_id,sequence,effect_id,effect_version_id,actor_id,source_kind,source_id,created_at,expires_at,payload) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,sqlc.arg(payload)::text::jsonb);
-- name: Event :one
SELECT * FROM app.room_effect_events WHERE id=$1;
-- name: Source :one
SELECT payload FROM app.room_effect_events WHERE source_kind=$1 AND source_id=$2;
-- name: Active :many
SELECT e.payload FROM app.room_effect_events e JOIN app.effect_catalog c ON c.id=e.effect_id JOIN app.effect_versions v ON v.id=e.effect_version_id JOIN app.delivery_assets a ON a.id=v.asset_id WHERE e.session_id=$1 AND e.sequence>sqlc.arg(after_sequence)::bigint AND e.expires_at>clock_timestamp() AND c.enabled AND c.current_version=v.id AND a.state='ready' AND a.expires_at>clock_timestamp() AND v.valid_until>clock_timestamp() ORDER BY e.sequence LIMIT 10;
-- name: Gift :one
SELECT g.*,o.created_at FROM app.room_gifts g JOIN app.wallet_operations o ON o.id=g.operation_id AND o.kind='gift' AND o.actor_id=g.sender_id AND o.target_id=g.recipient_id WHERE g.operation_id=$1 AND NOT EXISTS(SELECT 1 FROM app.social_edges b WHERE b.kind='block' AND ((b.owner_id=g.sender_id AND b.peer_id=g.recipient_id) OR (b.peer_id=g.sender_id AND b.owner_id=g.recipient_id))) AND o.created_at>clock_timestamp()-interval '30 seconds' AND (SELECT count(*)>=2 AND sum(delta)=0 FROM app.wallet_entries WHERE operation_id=o.id);
-- name: Linked :one
SELECT EXISTS(SELECT 1 FROM app.event_effect_links l JOIN app.scheduled_events e ON e.id=l.event_id WHERE l.event_id=sqlc.arg(event)::text AND l.effect_id=sqlc.arg(effect)::text AND e.room_id=sqlc.arg(room)::text AND e.state='live' AND app.event_visible(sqlc.arg(viewer)::text,e.id));
-- name: LinkAuthority :one
SELECT owner_id,app.event_visible(sqlc.arg(viewer)::text,id)::boolean AS visible FROM app.scheduled_events WHERE id=sqlc.arg(event)::text;
-- name: Link :exec
INSERT INTO app.event_effect_links(event_id,effect_id) VALUES($1,$2) ON CONFLICT(event_id) DO UPDATE SET effect_id=EXCLUDED.effect_id;
-- name: Lease :one
SELECT EXISTS(SELECT 1 FROM app.delivery_outbox WHERE id=$1 AND lease_id=$2 AND state='running' AND lease_until>clock_timestamp());
-- name: Expire :exec
UPDATE app.delivery_outbox SET state='skipped',error_code='EFFECT_EXPIRED',lease_until=NULL WHERE id IN(SELECT o.id FROM app.delivery_outbox o JOIN app.room_effect_events e ON e.id=o.aggregate_id WHERE o.topic='room_effect' AND e.expires_at<=clock_timestamp() AND (o.state='pending' OR o.state='running' AND o.lease_until<clock_timestamp()) LIMIT 1000);
-- name: PruneOutbox :exec
DELETE FROM app.delivery_outbox WHERE id IN(SELECT id FROM app.delivery_outbox WHERE topic IN('room_effect','gift_effect') AND created_at<clock_timestamp()-interval '24 hours' AND state IN('delivered','skipped','failed') LIMIT 1000);
-- name: PruneEvents :exec
DELETE FROM app.room_effect_events WHERE id IN(SELECT e.id FROM app.room_effect_events e WHERE e.expires_at<clock_timestamp()-interval '24 hours' AND NOT EXISTS(SELECT 1 FROM app.delivery_outbox o WHERE o.topic='room_effect' AND o.aggregate_id=e.id) ORDER BY e.expires_at LIMIT 1000);

-- name: CatalogCount :one
SELECT count(*)::integer FROM (SELECT id FROM app.effect_catalog LIMIT 64) bounded;
-- name: ExpireGift :exec
UPDATE app.delivery_outbox SET state='skipped',error_code='EFFECT_EXPIRED',lease_until=NULL WHERE id IN(SELECT id FROM app.delivery_outbox WHERE topic='gift_effect' AND created_at<=clock_timestamp()-interval '30 seconds' AND (state='pending' OR state='running' AND lease_until<clock_timestamp()) LIMIT 1000);
