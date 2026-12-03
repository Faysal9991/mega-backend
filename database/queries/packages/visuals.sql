-- name: VisualVersion :one
SELECT v.id,v.package_id,v.previous_id,v.priority,v.bubble_color,v.created_at,
 COALESCE((SELECT jsonb_object_agg(a.category,a.asset_id) FROM app.package_visual_assets a WHERE a.version_id=v.id),'{}'::jsonb)::text AS assets
FROM app.package_visual_versions v JOIN app.package_visual_heads h ON h.version_id=v.id WHERE h.package_id=$1;
-- name: VisualHistory :many
SELECT v.id,v.package_id,v.previous_id,v.priority,v.bubble_color,v.created_at,
 COALESCE((SELECT jsonb_object_agg(a.category,a.asset_id) FROM app.package_visual_assets a WHERE a.version_id=v.id),'{}'::jsonb)::text AS assets
FROM app.package_visual_versions v WHERE v.package_id=$1 AND v.id>$2 ORDER BY v.id LIMIT sqlc.arg(page_limit);
-- name: InsertVisualVersion :exec
INSERT INTO app.package_visual_versions(id,package_id,previous_id,priority,bubble_color,actor_id,reason) VALUES($1,$2,sqlc.narg(previous_id),$3,$4,$5,$6);
-- name: InsertVisualAsset :exec
INSERT INTO app.package_visual_assets(version_id,category,asset_id) VALUES($1,$2,$3);
-- name: SwitchVisualVersion :one
INSERT INTO app.package_visual_heads(package_id,version_id)
SELECT sqlc.arg(package_id)::text,sqlc.arg(version_id)::text WHERE sqlc.arg(previous)::text='' OR EXISTS(SELECT 1 FROM app.package_visual_heads WHERE package_id=sqlc.arg(package_id))
ON CONFLICT(package_id) DO UPDATE SET version_id=EXCLUDED.version_id WHERE package_visual_heads.version_id=sqlc.arg(previous)::text RETURNING version_id;
-- name: PackageVisualAsset :one
SELECT id,format,transparent,overlay_eligible,processing_profile FROM app.delivery_assets WHERE id=$1 AND package_id=$2 AND purpose=$3 AND owner_id=$4 AND state='ready';
-- name: EffectiveVisuals :many
WITH terms AS MATERIALIZED (
 SELECT e.package_id,max(e.expires_at) AS active_until FROM app.package_entitlements e
 WHERE e.account_id=sqlc.arg(account_id) AND e.starts_at<=statement_timestamp() AND e.expires_at>statement_timestamp()
 AND NOT EXISTS(SELECT 1 FROM app.package_revocations r WHERE r.entitlement_id=e.id)
 GROUP BY e.package_id
), eligible AS (
 SELECT p.id,h.version_id,v.priority,v.bubble_color,terms.active_until FROM terms
 JOIN app.package_catalog p ON p.id=terms.package_id
 JOIN app.package_versions c ON c.id=p.current_version AND c.active
 JOIN app.package_visual_heads h ON h.package_id=p.id JOIN app.package_visual_versions v ON v.id=h.version_id
 WHERE EXISTS(SELECT 1 FROM app.identity_accounts a WHERE a.id=sqlc.arg(account_id) AND a.status='active')
), choices AS (
 SELECT e.id,e.version_id,e.priority,a.category,a.asset_id,e.bubble_color,e.active_until FROM eligible e JOIN app.package_visual_assets a ON a.version_id=e.version_id
 UNION ALL SELECT id,version_id,priority,'bubble_color','',bubble_color,active_until FROM eligible WHERE bubble_color<>''
), chosen AS (
 SELECT DISTINCT ON(c.category) c.* FROM choices c LEFT JOIN app.delivery_assets a ON a.id=c.asset_id
 WHERE (c.category='bubble_color' OR a.state='ready')
 AND (c.category NOT IN('badge','entrance') OR EXISTS(SELECT 1 FROM app.access_owners owner WHERE owner.account_id=sqlc.arg(account_id)) OR NOT EXISTS(SELECT 1 FROM app.access_overrides override WHERE override.account_id=sqlc.arg(account_id) AND override.room_id='' AND override.action=CASE c.category WHEN 'badge' THEN 'benefit.badge' ELSE 'benefit.entrance' END AND NOT override.allowed AND override.expires_at>statement_timestamp()))
 ORDER BY c.category,c.priority DESC,c.id ASC
)
SELECT jsonb_build_object('category',c.category,'package_id',c.id,'visual_version_id',c.version_id,'priority',c.priority,'valid_until',to_char(c.active_until AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
 'bubble_color',CASE WHEN c.category='bubble_color' THEN c.bubble_color ELSE '' END,
 'asset_id',c.asset_id,'asset_version',COALESCE(a.id,''),'format',COALESCE(a.format,'color'),'processing_profile',COALESCE(a.processing_profile,''),'fps',COALESCE(a.fps,0),'embedded_images',COALESCE(a.embedded_images,0),'decoded_pixels',COALESCE(a.decoded_pixels,0),'overlay_eligible',COALESCE(a.overlay_eligible,false),
 'url',COALESCE(a.public_url,''),'thumbnail_url',CASE WHEN a.public_url<>'' AND a.approved_key<>'' AND a.thumbnail_key<>'' AND right(a.public_url,length(a.approved_key))=a.approved_key THEN left(a.public_url,length(a.public_url)-length(a.approved_key))||a.thumbnail_key ELSE '' END,'width',COALESCE(a.width,0),'height',COALESCE(a.height,0),
 'frame_count',COALESCE(a.frame_count,0),'duration_ms',COALESCE(a.duration_ms,0),'transparent',COALESCE(a.transparent,false))::text AS visual
FROM chosen c LEFT JOIN app.delivery_assets a ON a.id=c.asset_id ORDER BY c.category;
-- name: InsertAdminGrant :exec
INSERT INTO app.package_admin_grants(id,version_id,actor_id,reason,created_at) VALUES($1,$2,$3,$4,$5);
-- name: InsertGrantOperation :exec
INSERT INTO app.package_grant_operations(id,grant_id,revision,kind,entitlement_id,actor_id,reason,starts_at,expires_at,created_at) VALUES($1,$2,$3,$4,sqlc.narg(entitlement_id),$5,$6,$7,$8,$9);
-- name: GrantState :one
SELECT g.id,e.account_id,e.package_id,g.version_id,o.id AS operation_id,o.revision,o.kind,o.starts_at,o.expires_at
FROM app.package_admin_grants g JOIN app.package_entitlements e ON e.id=g.id
JOIN LATERAL(SELECT id,revision,kind,starts_at,expires_at FROM app.package_grant_operations WHERE grant_id=g.id ORDER BY revision DESC LIMIT 1)o ON true
WHERE g.id=$1;
-- name: RevokeGrantSegments :exec
INSERT INTO app.package_revocations(entitlement_id,actor_id)
SELECT o.entitlement_id,sqlc.arg(actor_id) FROM app.package_grant_operations o WHERE o.grant_id=sqlc.arg(grant_id) AND o.entitlement_id IS NOT NULL ON CONFLICT(entitlement_id) DO NOTHING;
-- name: GrantHistory :many
SELECT o.id,o.grant_id,o.revision,o.kind,o.entitlement_id,o.actor_id,o.reason,o.starts_at,o.expires_at,o.created_at,e.account_id,e.package_id,g.version_id
FROM app.package_grant_operations o JOIN app.package_admin_grants g ON g.id=o.grant_id JOIN app.package_entitlements e ON e.id=g.id
WHERE o.grant_id=sqlc.arg(grant_id) AND o.revision>CASE WHEN sqlc.arg(cursor)::text='' THEN 0::bigint ELSE (SELECT previous.revision FROM app.package_grant_operations previous WHERE previous.grant_id=sqlc.arg(grant_id) AND previous.id=sqlc.arg(cursor)) END ORDER BY o.revision LIMIT sqlc.arg(page_limit);
-- name: GrantTargetEligible :one
SELECT EXISTS(SELECT 1 FROM app.identity_accounts WHERE id=$1 AND status='active');
-- name: EntitlementSource :one
SELECT source FROM app.package_entitlements WHERE id=$1;

-- name: MyGrants :many
SELECT g.id,e.account_id,e.package_id,g.version_id,g.actor_id,g.reason,g.created_at,o.id AS operation_id,o.revision,o.kind,e.starts_at,o.expires_at,
 CASE WHEN o.kind='revoke' THEN o.created_at ELSE NULL END::timestamptz AS revoked_at
FROM app.package_admin_grants g JOIN app.package_entitlements e ON e.id=g.id
JOIN LATERAL(SELECT id,revision,kind,expires_at,created_at FROM app.package_grant_operations WHERE grant_id=g.id ORDER BY revision DESC LIMIT 1)o ON true
WHERE e.account_id=$1 AND g.id>$2 ORDER BY g.id LIMIT sqlc.arg(page_limit);

-- name: LockGrantTarget :one
SELECT id FROM app.identity_accounts WHERE id=$1 AND status='active' FOR UPDATE;


-- name: EffectiveVisualsBatch :many
WITH terms AS MATERIALIZED (
 SELECT e.account_id,e.package_id,max(e.expires_at) AS active_until FROM app.package_entitlements e
 WHERE e.account_id=ANY(sqlc.arg(account_ids)::text[]) AND e.starts_at<=statement_timestamp() AND e.expires_at>statement_timestamp()
 AND NOT EXISTS(SELECT 1 FROM app.package_revocations r WHERE r.entitlement_id=e.id)
 GROUP BY e.account_id,e.package_id
), eligible AS (
 SELECT terms.account_id,p.id,h.version_id,v.priority,v.bubble_color,terms.active_until FROM terms
 JOIN app.package_catalog p ON p.id=terms.package_id
 JOIN app.package_versions c ON c.id=p.current_version AND c.active
 JOIN app.package_visual_heads h ON h.package_id=p.id JOIN app.package_visual_versions v ON v.id=h.version_id
 WHERE EXISTS(SELECT 1 FROM app.identity_accounts a WHERE a.id=terms.account_id AND a.status='active')
), choices AS (
 SELECT e.account_id,e.id,e.version_id,e.priority,a.category,a.asset_id,e.bubble_color,e.active_until FROM eligible e JOIN app.package_visual_assets a ON a.version_id=e.version_id
 UNION ALL SELECT account_id,id,version_id,priority,'bubble_color','',bubble_color,active_until FROM eligible WHERE bubble_color<>''
), chosen AS (
 SELECT DISTINCT ON(c.account_id,c.category) c.* FROM choices c LEFT JOIN app.delivery_assets a ON a.id=c.asset_id
 WHERE (c.category='bubble_color' OR a.state='ready')
 AND (c.category NOT IN('badge','entrance') OR EXISTS(SELECT 1 FROM app.access_owners owner WHERE owner.account_id=c.account_id) OR NOT EXISTS(SELECT 1 FROM app.access_overrides override WHERE override.account_id=c.account_id AND override.room_id='' AND override.action=CASE c.category WHEN 'badge' THEN 'benefit.badge' ELSE 'benefit.entrance' END AND NOT override.allowed AND override.expires_at>statement_timestamp()))
 ORDER BY c.account_id,c.category,c.priority DESC,c.id ASC
)
SELECT c.account_id,jsonb_build_object('category',c.category,'package_id',c.id,'visual_version_id',c.version_id,'priority',c.priority,'valid_until',to_char(c.active_until AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
 'bubble_color',CASE WHEN c.category='bubble_color' THEN c.bubble_color ELSE '' END,
 'asset_id',c.asset_id,'asset_version',COALESCE(a.id,''),'format',COALESCE(a.format,'color'),'processing_profile',COALESCE(a.processing_profile,''),'fps',COALESCE(a.fps,0),'embedded_images',COALESCE(a.embedded_images,0),'decoded_pixels',COALESCE(a.decoded_pixels,0),'overlay_eligible',COALESCE(a.overlay_eligible,false),
 'url',COALESCE(a.public_url,''),'thumbnail_url',CASE WHEN a.public_url<>'' AND a.approved_key<>'' AND a.thumbnail_key<>'' AND right(a.public_url,length(a.approved_key))=a.approved_key THEN left(a.public_url,length(a.public_url)-length(a.approved_key))||a.thumbnail_key ELSE '' END,'width',COALESCE(a.width,0),'height',COALESCE(a.height,0),
 'frame_count',COALESCE(a.frame_count,0),'duration_ms',COALESCE(a.duration_ms,0),'transparent',COALESCE(a.transparent,false))::text AS visual
FROM chosen c LEFT JOIN app.delivery_assets a ON a.id=c.asset_id ORDER BY c.account_id,c.category;
