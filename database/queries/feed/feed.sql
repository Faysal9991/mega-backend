-- name: Ready :one
SELECT count(*)=1 AS ready FROM unnest(ARRAY['app.feed_commands']) AS names(name) WHERE to_regclass(name) IS NOT NULL;
-- name: Discover :one
SELECT p.author_id,coalesce(o.author_id,'')::text AS original_author,coalesce(p.original_id,p.id)::text AS root_id FROM app.feed_posts p LEFT JOIN app.feed_posts o ON o.id=p.original_id WHERE p.id=$1;
-- name: Post :one
SELECT * FROM app.feed_posts WHERE id=$1 FOR UPDATE;
-- name: Visible :one
SELECT app.feed_visible($1,$2);
-- name: PairAllowed :one
SELECT app.feed_pair_allowed($1,$2);
-- name: Get :one
SELECT app.feed_document($1,$2)::jsonb AS document;
-- name: AddPost :one
INSERT INTO app.feed_posts(id,author_id,body,visibility,original_id) VALUES($1,$2,$3,$4,NULLIF(sqlc.arg(original)::text,'')) RETURNING *;
-- name: Edit :one
UPDATE app.feed_posts SET body=$2,visibility=$3,revision=revision+1,edited_at=clock_timestamp() WHERE id=$1 RETURNING *;
-- name: DeletePost :exec
UPDATE app.feed_posts SET body='',deleted=true,deleted_at=clock_timestamp(),revision=revision+1 WHERE id=$1 AND NOT deleted;
-- name: SaveEdit :exec
INSERT INTO app.feed_edits(post_id,revision,body,visibility,image_ids) SELECT p.id,p.revision,p.body,p.visibility,coalesce(ARRAY(SELECT asset_id FROM app.feed_images WHERE post_id=p.id ORDER BY position),'{}'::text[]) FROM app.feed_posts p WHERE p.id=$1;
-- name: ClearImages :exec
DELETE FROM app.feed_images WHERE post_id=$1;
-- name: Assets :many
SELECT id FROM app.delivery_assets WHERE id=ANY(sqlc.arg(ids)::text[]) AND owner_id=$1 AND target_id=$1 AND purpose='feed_image' AND state='ready' AND public_url='' AND approved_key<>'' ORDER BY id FOR SHARE;
-- name: AddImage :exec
INSERT INTO app.feed_images(post_id,asset_id,position) VALUES($1,$2,$3);
-- name: Image :one
SELECT a.id FROM app.feed_posts p JOIN app.feed_images i ON i.post_id=coalesce(p.original_id,p.id) JOIN app.delivery_assets a ON a.id=i.asset_id WHERE p.id=$1 AND a.id=$2 AND a.state='ready' AND a.purpose='feed_image' AND a.public_url='' AND app.feed_visible(sqlc.arg(actor)::text,p.id);
-- name: SetReaction :one
INSERT INTO app.feed_reactions(post_id,actor_id,event_id,emoji) VALUES($1,$2,$3,$4) ON CONFLICT(post_id,actor_id) DO UPDATE SET emoji=excluded.emoji,event_id=excluded.event_id WHERE app.feed_reactions.emoji<>excluded.emoji RETURNING event_id;
-- name: RemoveReaction :exec
DELETE FROM app.feed_reactions WHERE post_id=$1 AND actor_id=$2;
-- name: Comment :one
SELECT * FROM app.feed_comments WHERE id=$1 AND post_id=$2;
-- name: CommentAuthor :one
SELECT author_id FROM app.feed_comments WHERE id=$1 AND post_id=$2;
-- name: CommentVisible :one
SELECT app.feed_comment_visible($1,$2);
-- name: AddComment :one
INSERT INTO app.feed_comments(id,post_id,author_id,parent_id,depth,body) VALUES($1,$2,$3,NULLIF(sqlc.arg(parent)::text,''),$4,$5) RETURNING *;
-- name: DeleteComment :exec
UPDATE app.feed_comments SET body='',deleted=true,deleted_at=clock_timestamp() WHERE id=$1 AND NOT deleted;
-- name: Hide :exec
INSERT INTO app.feed_hidden(actor_id,post_id) VALUES($1,$2) ON CONFLICT DO NOTHING;
-- name: Unhide :exec
DELETE FROM app.feed_hidden WHERE actor_id=$1 AND post_id=$2;
-- name: Report :exec
INSERT INTO app.feed_reports(id,post_id,actor_id,reason) VALUES($1,$2,$3,$4);
-- name: Command :one
SELECT fingerprint,post_id,result FROM app.feed_commands WHERE actor_id=$1 AND key=$2;
-- name: SaveCommand :exec
INSERT INTO app.feed_commands(actor_id,key,fingerprint,post_id,result) VALUES($1,$2,$3,$4,sqlc.arg(result)::text::jsonb);
-- name: ClearMentions :exec
UPDATE app.feed_mentions SET active=false WHERE post_id=$1 AND comment_id=$2 AND NOT(target_id=ANY(sqlc.arg(targets)::text[]));
-- name: Mention :one
INSERT INTO app.feed_mentions(id,post_id,comment_id,target_id,actor_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT(post_id,comment_id,target_id) DO UPDATE SET id=excluded.id,active=true WHERE NOT app.feed_mentions.active RETURNING id;
-- name: Notification :exec
INSERT INTO app.notifications(id,account_id,kind,reference,payload) SELECT $1,$2,'feed_event',$3,sqlc.arg(payload)::text::jsonb WHERE app.feed_notification_visible($2,sqlc.arg(payload)::text::jsonb);
-- name: List :one
WITH candidates AS MATERIALIZED(
 SELECT p.id,p.seq FROM app.feed_posts p WHERE NOT p.deleted AND p.seq<sqlc.arg(before_seq)::bigint
 ORDER BY p.seq DESC LIMIT 201
), scan AS MATERIALIZED(SELECT * FROM candidates ORDER BY seq DESC LIMIT 200),eligible AS MATERIALIZED(
 SELECT w.id,w.seq FROM scan w JOIN app.feed_posts p ON p.id=w.id
 WHERE app.feed_visible(sqlc.arg(actor)::text,p.id)
 AND (sqlc.arg(mode)::text<>'public' OR p.visibility='public')
 AND (sqlc.arg(mode)::text<>'friends' OR p.author_id=sqlc.arg(actor)::text OR app.feed_friends(sqlc.arg(actor)::text,p.author_id))
 AND (sqlc.arg(mode)::text<>'following' OR p.author_id=sqlc.arg(actor)::text OR EXISTS(SELECT 1 FROM app.social_edges e WHERE e.owner_id=sqlc.arg(actor)::text AND e.peer_id=p.author_id AND e.kind='follow'))
 ORDER BY w.seq DESC LIMIT (sqlc.arg(page_limit)::integer+1)
),page AS(SELECT * FROM eligible ORDER BY seq DESC LIMIT sqlc.arg(page_limit)::integer)
SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(app.feed_document(sqlc.arg(actor)::text,id) ORDER BY seq DESC) FROM page),'[]'::jsonb),'has_more',EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) OR EXISTS(SELECT 1 FROM candidates OFFSET 200),'next_cursor',CASE WHEN EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) THEN (SELECT min(seq)::text FROM page) WHEN EXISTS(SELECT 1 FROM candidates OFFSET 200) THEN (SELECT min(seq)::text FROM scan) ELSE NULL END)::jsonb AS page;
-- name: PublicList :one
WITH candidates AS MATERIALIZED(
 SELECT p.id,p.seq FROM app.feed_posts p WHERE NOT p.deleted AND p.visibility='public' AND p.seq<sqlc.arg(before_seq)::bigint
 ORDER BY p.seq DESC LIMIT 201
), scan AS MATERIALIZED(SELECT * FROM candidates ORDER BY seq DESC LIMIT 200),eligible AS MATERIALIZED(
 SELECT w.id,w.seq FROM scan w JOIN app.feed_posts p ON p.id=w.id
 WHERE app.feed_visible(sqlc.arg(actor)::text,p.id)
 AND (sqlc.arg(mode)::text<>'public' OR p.visibility='public')
 AND (sqlc.arg(mode)::text<>'friends' OR p.author_id=sqlc.arg(actor)::text OR app.feed_friends(sqlc.arg(actor)::text,p.author_id))
 AND (sqlc.arg(mode)::text<>'following' OR p.author_id=sqlc.arg(actor)::text OR EXISTS(SELECT 1 FROM app.social_edges e WHERE e.owner_id=sqlc.arg(actor)::text AND e.peer_id=p.author_id AND e.kind='follow'))
 ORDER BY w.seq DESC LIMIT (sqlc.arg(page_limit)::integer+1)
),page AS(SELECT * FROM eligible ORDER BY seq DESC LIMIT sqlc.arg(page_limit)::integer)
SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(app.feed_document(sqlc.arg(actor)::text,id) ORDER BY seq DESC) FROM page),'[]'::jsonb),'has_more',EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) OR EXISTS(SELECT 1 FROM candidates OFFSET 200),'next_cursor',CASE WHEN EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) THEN (SELECT min(seq)::text FROM page) WHEN EXISTS(SELECT 1 FROM candidates OFFSET 200) THEN (SELECT min(seq)::text FROM scan) ELSE NULL END)::jsonb AS page;
-- name: ProfileList :one
WITH candidates AS MATERIALIZED(
 SELECT p.id,p.seq FROM app.feed_posts p WHERE NOT p.deleted AND p.author_id=sqlc.arg(profile)::text AND p.seq<sqlc.arg(before_seq)::bigint
 ORDER BY p.seq DESC LIMIT 201
), scan AS MATERIALIZED(SELECT * FROM candidates ORDER BY seq DESC LIMIT 200),eligible AS MATERIALIZED(
 SELECT w.id,w.seq FROM scan w JOIN app.feed_posts p ON p.id=w.id
 WHERE app.feed_visible(sqlc.arg(actor)::text,p.id)
 AND (sqlc.arg(mode)::text<>'public' OR p.visibility='public')
 AND (sqlc.arg(mode)::text<>'friends' OR p.author_id=sqlc.arg(actor)::text OR app.feed_friends(sqlc.arg(actor)::text,p.author_id))
 AND (sqlc.arg(mode)::text<>'following' OR p.author_id=sqlc.arg(actor)::text OR EXISTS(SELECT 1 FROM app.social_edges e WHERE e.owner_id=sqlc.arg(actor)::text AND e.peer_id=p.author_id AND e.kind='follow'))
 ORDER BY w.seq DESC LIMIT (sqlc.arg(page_limit)::integer+1)
),page AS(SELECT * FROM eligible ORDER BY seq DESC LIMIT sqlc.arg(page_limit)::integer)
SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(app.feed_document(sqlc.arg(actor)::text,id) ORDER BY seq DESC) FROM page),'[]'::jsonb),'has_more',EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) OR EXISTS(SELECT 1 FROM candidates OFFSET 200),'next_cursor',CASE WHEN EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) THEN (SELECT min(seq)::text FROM page) WHEN EXISTS(SELECT 1 FROM candidates OFFSET 200) THEN (SELECT min(seq)::text FROM scan) ELSE NULL END)::jsonb AS page;
-- name: Comments :one
WITH candidates AS MATERIALIZED(SELECT * FROM app.feed_comments WHERE post_id=$1 AND seq>sqlc.arg(after_seq)::bigint ORDER BY seq LIMIT 201),scan AS MATERIALIZED(SELECT * FROM candidates ORDER BY seq LIMIT 200),eligible AS MATERIALIZED(SELECT * FROM scan WHERE app.feed_comment_visible(sqlc.arg(actor)::text,id) ORDER BY seq LIMIT (sqlc.arg(page_limit)::integer+1)),page AS(SELECT * FROM eligible ORDER BY seq LIMIT sqlc.arg(page_limit)::integer)
SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(jsonb_build_object('comment_id',c.id,'post_id',c.post_id,'author_id',CASE WHEN c.deleted THEN NULL ELSE c.author_id END,'parent_comment_id',c.parent_id,'depth',c.depth,'text',CASE WHEN c.deleted THEN '' ELSE c.body END,'deleted',c.deleted,'created_at',to_char(c.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')) ORDER BY c.seq) FROM page c),'[]'::jsonb),'has_more',EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) OR EXISTS(SELECT 1 FROM candidates OFFSET 200),'next_cursor',CASE WHEN EXISTS(SELECT 1 FROM eligible OFFSET sqlc.arg(page_limit)::integer) THEN (SELECT max(seq)::text FROM page) WHEN EXISTS(SELECT 1 FROM candidates OFFSET 200) THEN (SELECT max(seq)::text FROM scan) ELSE NULL END)::jsonb AS page;
-- name: Hidden :one
SELECT EXISTS(SELECT 1 FROM app.feed_hidden WHERE actor_id=$1 AND post_id=$2);
