-- name: Ready :one
SELECT to_regclass('app.scheduled_events') IS NOT NULL AND to_regclass('app.event_notices') IS NOT NULL;
-- name: Clock :one
SELECT clock_timestamp()::timestamptz;
-- name: Discover :one
SELECT owner_id FROM app.scheduled_events WHERE id=$1;
-- name: BookingOwner :one
SELECT account_id FROM app.event_bookings WHERE id=$1 AND event_id=$2;
-- name: Lock :one
SELECT * FROM app.scheduled_events WHERE id=$1 FOR UPDATE;
-- name: Visible :one
SELECT app.event_visible($1,$2)::boolean;
-- name: Pair :one
SELECT (app.event_pair_allowed($1,$2) AND app.feed_friends($1,$2))::boolean;
-- name: CategoryEnabled :one
SELECT enabled FROM app.event_categories WHERE code=$1;
-- name: Asset :one
SELECT id FROM app.delivery_assets WHERE id=$1 AND owner_id=$2 AND purpose='event_poster' AND state='ready' AND public_url='' AND approved_key<>'' FOR SHARE;
-- name: Add :one
INSERT INTO app.scheduled_events(id,owner_id,category,title,description,poster_asset_id,starts_at,ends_at,room_type,visibility,capacity)
SELECT sqlc.arg(id)::text,sqlc.arg(owner)::text,j->>'category',j->>'title',j->>'description',nullif(j->>'poster_asset_id',''),(j->>'starts_at')::timestamptz,(j->>'ends_at')::timestamptz,j->>'room_type',j->>'visibility',(j->>'capacity')::integer FROM (SELECT sqlc.arg(details)::text::jsonb AS j) d RETURNING *;
-- name: Edit :exec
UPDATE app.scheduled_events SET category=j->>'category',title=j->>'title',description=j->>'description',poster_asset_id=nullif(j->>'poster_asset_id',''),starts_at=(j->>'starts_at')::timestamptz,ends_at=(j->>'ends_at')::timestamptz,room_type=j->>'room_type',visibility=j->>'visibility',capacity=(j->>'capacity')::integer FROM (SELECT sqlc.arg(details)::text::jsonb AS j)d WHERE id=sqlc.arg(id)::text;
-- name: Transition :one
UPDATE app.scheduled_events SET state=$2,revision=revision+1,schedule_revision=schedule_revision+sqlc.arg(schedule_delta)::bigint,updated_at=clock_timestamp(),room_id=coalesce(nullif(sqlc.arg(room)::text,''),room_id) WHERE id=$1 RETURNING *;
-- name: Room :one
SELECT owner_id,kind,state,capacity,visibility FROM app.live_rooms WHERE id=$1 FOR SHARE;
-- name: Audience :one
SELECT count(*)::integer AS total,count(*) FILTER(WHERE rsvp='going')::integer AS going FROM app.event_audience WHERE event_id=$1;
-- name: SetAudience :exec
INSERT INTO app.event_audience(event_id,account_id,invited,rsvp) VALUES($1,$2,$3,$4) ON CONFLICT(event_id,account_id) DO UPDATE SET invited=CASE WHEN sqlc.arg(set_invite)::boolean THEN EXCLUDED.invited ELSE app.event_audience.invited END,rsvp=EXCLUDED.rsvp;
-- name: Attendee :one
SELECT invited,rsvp FROM app.event_audience WHERE event_id=$1 AND account_id=$2;
-- name: CancelAudience :exec
UPDATE app.event_audience SET rsvp=CASE WHEN account_id=$2 THEN 'going' ELSE 'interested' END WHERE event_id=$1 AND rsvp='going';
-- name: SlotCount :one
SELECT count(*)::integer FROM app.event_slots WHERE event_id=$1;
-- name: SlotOverlap :one
SELECT EXISTS(SELECT 1 FROM app.event_slots WHERE event_id=$1 AND state='active' AND starts_at<sqlc.arg(ends_at)::timestamptz AND ends_at>sqlc.arg(starts_at)::timestamptz);
-- name: AddSlot :exec
INSERT INTO app.event_slots(id,event_id,title,starts_at,ends_at,capacity) VALUES($1,$2,$3,$4,$5,$6);
-- name: Slot :one
SELECT * FROM app.event_slots WHERE id=$1 AND event_id=$2;
-- name: CancelSlots :exec
UPDATE app.event_slots SET state='canceled' WHERE event_id=$1 AND (sqlc.arg(slot)::text='' OR id=sqlc.arg(slot)::text);
-- name: CancelBookings :exec
UPDATE app.event_bookings SET state='canceled',updated_at=clock_timestamp() WHERE event_id=$1 AND state IN('pending','approved') AND (sqlc.arg(slot)::text='' OR slot_id=sqlc.arg(slot)::text);
-- name: BookingCount :one
SELECT count(*)::integer FROM app.event_bookings WHERE event_id=$1;
-- name: AddBooking :one
INSERT INTO app.event_bookings(id,event_id,slot_id,account_id) VALUES($1,$2,$3,$4) ON CONFLICT(slot_id,account_id) DO UPDATE SET account_id=EXCLUDED.account_id RETURNING *;
-- name: Booking :one
SELECT * FROM app.event_bookings WHERE id=$1 AND event_id=$2;
-- name: Approvals :one
SELECT count(*)::integer FROM app.event_bookings WHERE slot_id=$1 AND state='approved';
-- name: Conflict :one
SELECT EXISTS(SELECT 1 FROM app.event_bookings b JOIN app.event_slots s ON s.id=b.slot_id JOIN app.scheduled_events e ON e.id=b.event_id WHERE b.account_id=$1 AND b.state='approved' AND b.id<>sqlc.arg(booking)::text AND s.state='active' AND e.state IN('published','rescheduled','live') AND s.starts_at<sqlc.arg(ends_at)::timestamptz AND s.ends_at>sqlc.arg(starts_at)::timestamptz);
-- name: Decide :exec
UPDATE app.event_bookings SET state=$2,updated_at=clock_timestamp() WHERE id=$1;
-- name: Command :one
SELECT fingerprint,result FROM app.event_commands WHERE actor_id=$1 AND key=$2;
-- name: SaveCommand :exec
INSERT INTO app.event_commands(actor_id,key,fingerprint,result) VALUES($1,$2,$3,sqlc.arg(result)::text::jsonb);
-- name: Audit :exec
INSERT INTO app.event_audit(id,event_id,actor_id,action,reason,details) VALUES($1,nullif(sqlc.arg(event)::text,''),nullif(sqlc.arg(actor)::text,''),$2,$3,sqlc.arg(details)::text::jsonb);
-- name: Get :one
SELECT app.event_document($1,$2)::jsonb;
-- name: List :many
SELECT e.starts_at,e.id,app.event_document(sqlc.arg(actor)::text,e.id)::jsonb AS document FROM app.scheduled_events e WHERE (e.starts_at,e.id)>(sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text) AND app.event_visible(sqlc.arg(actor)::text,e.id) AND e.state IN('published','rescheduled','live') AND e.ends_at>statement_timestamp() ORDER BY e.starts_at,e.id LIMIT sqlc.arg(page_limit)::integer;
-- name: Mine :many
SELECT e.starts_at,e.id,app.event_document(sqlc.arg(actor)::text,e.id)::jsonb AS document FROM app.scheduled_events e WHERE (e.starts_at,e.id)>(sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text) AND app.event_visible(sqlc.arg(actor)::text,e.id) AND e.owner_id=sqlc.arg(actor)::text ORDER BY e.starts_at,e.id LIMIT sqlc.arg(page_limit)::integer;
-- name: Invited :many
SELECT e.starts_at,e.id,app.event_document(sqlc.arg(actor)::text,e.id)::jsonb AS document FROM app.scheduled_events e WHERE (e.starts_at,e.id)>(sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text) AND app.event_visible(sqlc.arg(actor)::text,e.id) AND e.state IN('published','rescheduled','live') AND e.ends_at>statement_timestamp() AND EXISTS(SELECT 1 FROM app.event_audience a WHERE a.event_id=e.id AND a.account_id=sqlc.arg(actor)::text AND a.invited) ORDER BY e.starts_at,e.id LIMIT sqlc.arg(page_limit)::integer;
-- name: People :many
SELECT a.account_id,jsonb_build_object('account_id',a.account_id,'rsvp',a.rsvp)::jsonb AS document FROM app.event_audience a WHERE event_id=$1 AND account_id>sqlc.arg(after_id)::text AND rsvp<>'none' AND app.event_pair_allowed(sqlc.arg(actor)::text,a.account_id) AND app.event_visible(a.account_id,a.event_id) ORDER BY account_id LIMIT sqlc.arg(page_limit)::integer;
-- name: Performers :many
SELECT b.id,jsonb_build_object('booking_id',b.id,'slot_id',b.slot_id,'account_id',b.account_id,'state',b.state)::jsonb AS document FROM app.event_bookings b JOIN app.scheduled_events e ON e.id=b.event_id WHERE b.event_id=$1 AND b.id>sqlc.arg(after_id)::text AND (b.state='approved' OR b.account_id=sqlc.arg(actor)::text OR e.owner_id=sqlc.arg(actor)::text) AND app.event_pair_allowed(sqlc.arg(actor)::text,b.account_id) AND app.event_visible(b.account_id,b.event_id) ORDER BY b.id LIMIT sqlc.arg(page_limit)::integer;
-- name: Slots :one
SELECT coalesce(jsonb_agg(jsonb_build_object('slot_id',id,'title',title,'starts_at',starts_at,'ends_at',ends_at,'capacity',capacity,'state',state) ORDER BY starts_at,id),'[]'::jsonb)::jsonb FROM app.event_slots WHERE event_id=sqlc.arg(event)::text AND (state='active' OR EXISTS(SELECT 1 FROM app.scheduled_events e WHERE e.id=event_id AND e.owner_id=sqlc.arg(actor)::text));
-- name: Poster :one
SELECT poster_asset_id::text FROM app.scheduled_events WHERE id=$1 AND poster_asset_id IS NOT NULL AND app.event_visible($2,id);
-- name: Categories :one
SELECT coalesce(jsonb_agg(jsonb_build_object('code',code,'label',label,'enabled',enabled,'revision',revision) ORDER BY code),'[]'::jsonb)::jsonb FROM app.event_categories;
-- name: Category :one
INSERT INTO app.event_categories(code,label,enabled) SELECT $1,$2,$3 WHERE sqlc.arg(expected)::bigint=0 AND (SELECT count(*) FROM (SELECT code FROM app.event_categories LIMIT 32) bounded)<32 ON CONFLICT(code) DO NOTHING RETURNING revision;
-- name: UpdateCategory :one
UPDATE app.event_categories SET label=$2,enabled=$3,revision=revision+1 WHERE code=$1 AND revision=sqlc.arg(expected)::bigint RETURNING revision;
-- name: Notice :exec
INSERT INTO app.event_notices(id,event_id,schedule_revision,kind,target_id) VALUES($1,$2,$3,$4,$5);
-- name: CancelNotices :exec
UPDATE app.delivery_outbox o SET state='skipped',lease_until=NULL,error_code='EVENT_REVISED' FROM app.event_notices n WHERE o.topic='event_notice' AND o.payload->>'notice_id'=n.id AND n.event_id=$1 AND o.state IN('pending','running');
-- name: NoticeLock :one
SELECT * FROM app.event_notices WHERE id=$1 FOR UPDATE;
-- name: NoticeProgress :exec
UPDATE app.event_notices SET cursor_account=$2,done=$3 WHERE id=$1;
-- name: NoticeRecipients :many
SELECT a.account_id FROM app.event_audience a WHERE a.event_id=$1 AND a.account_id>sqlc.arg(after_id)::text AND (sqlc.arg(target)::text='' OR a.account_id=sqlc.arg(target)::text) AND a.account_id<>sqlc.arg(host)::text AND app.event_visible(a.account_id,a.event_id) AND (NOT sqlc.arg(reminder)::boolean OR a.rsvp IN('interested','going')) ORDER BY a.account_id LIMIT 50;
-- name: Notifications :exec
INSERT INTO app.notifications(id,account_id,kind,reference,payload) SELECT md5(sqlc.arg(notice)::text||recipient),recipient,'scheduled_event',sqlc.arg(notice)::text,sqlc.arg(payload)::text::jsonb FROM unnest(sqlc.arg(recipients)::text[]) recipient ON CONFLICT DO NOTHING;
-- name: Lease :one
SELECT EXISTS(SELECT 1 FROM app.delivery_outbox WHERE id=$1 AND lease_id=$2 AND state='running' AND lease_until>clock_timestamp());
-- name: Due :many
SELECT id,owner_id FROM app.scheduled_events WHERE state IN('published','rescheduled','live') AND ends_at<=clock_timestamp() ORDER BY ends_at,id LIMIT 10;
-- name: NoticeRead :one
SELECT * FROM app.event_notices WHERE id=$1;
-- name: HasApproval :one
SELECT EXISTS(SELECT 1 FROM app.event_bookings WHERE event_id=$1 AND account_id=$2 AND state='approved');
-- name: RoomUsed :one
SELECT EXISTS(SELECT 1 FROM app.scheduled_events WHERE room_id=sqlc.arg(room)::text AND id<>sqlc.arg(event)::text);
