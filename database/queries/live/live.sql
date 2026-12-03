-- name: Agency :one
SELECT id,name,status,created_at FROM app.agencies WHERE id=$1;
-- name: CreateAgency :one
INSERT INTO app.agencies(id,name,status) VALUES($1,$2,'pending') RETURNING id,name,status,created_at;
-- name: UpdateAgency :one
UPDATE app.agencies SET name=$2,status=$3 WHERE id=$1 RETURNING id,name,status,created_at;
-- name: Agencies :many
SELECT id,name,status,created_at FROM app.agencies WHERE id>$1 ORDER BY id LIMIT $2;
-- name: Manager :one
SELECT EXISTS(SELECT 1 FROM app.agency_managers WHERE agency_id=$1 AND account_id=$2);
-- name: AddManager :exec
INSERT INTO app.agency_managers(agency_id,account_id) VALUES($1,$2) ON CONFLICT DO NOTHING;
-- name: RemoveManager :exec
DELETE FROM app.agency_managers WHERE agency_id=$1 AND account_id=$2;
-- name: Application :one
SELECT id,agency_id,account_id,classification,state,created_at,decided_at FROM app.host_applications WHERE id=$1;
-- name: Apply :one
INSERT INTO app.host_applications(id,agency_id,account_id,classification,state) VALUES($1,$2,$3,$4,'pending') RETURNING id,agency_id,account_id,classification,state,created_at,decided_at;
-- name: Decide :one
UPDATE app.host_applications SET state=$2,decided_at=clock_timestamp() WHERE id=$1 AND state='pending' RETURNING id,agency_id,account_id,classification,state,created_at,decided_at;
-- name: Applications :many
SELECT id,agency_id,account_id,classification,state,created_at,decided_at FROM app.host_applications WHERE agency_id=$1 AND id>$2 ORDER BY id LIMIT $3;
-- name: Association :one
SELECT id,account_id,agency_id,classification,effective_from,effective_until FROM app.agency_host_associations WHERE account_id=$1 AND effective_until IS NULL AND effective_from<=clock_timestamp();
-- name: History :many
SELECT id,account_id,agency_id,classification,effective_from,effective_until FROM app.agency_host_associations WHERE account_id=$1 AND id>$2 ORDER BY id LIMIT $3;
-- name: Room :one
SELECT id,session_id,provider_sid,owner_id,kind,title,state,capacity,seats,created_at,closed_at,visibility,announcement,seats_locked,locked,lock_actor_id,lock_changed_at,lock_revision FROM app.live_rooms WHERE id=$1;
-- name: SessionRoom :one
SELECT id,session_id,provider_sid,owner_id,kind,title,state,capacity,seats,created_at,closed_at,visibility,announcement,seats_locked,locked,lock_actor_id,lock_changed_at,lock_revision FROM app.live_rooms WHERE session_id=$1;
-- name: Rooms :many
SELECT id,session_id,provider_sid,owner_id,kind,title,state,capacity,seats,created_at,closed_at,visibility,announcement,seats_locked,locked,lock_actor_id,lock_changed_at,lock_revision FROM app.live_rooms WHERE id>$1 AND (sqlc.arg(admin)::boolean OR state='open') ORDER BY id LIMIT sqlc.arg(page_limit);
-- name: CreateRoom :one
INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats) VALUES($1,$2,$3,$4,$5,'opening',$6,$7) RETURNING id,session_id,provider_sid,owner_id,kind,title,state,capacity,seats,created_at,closed_at,visibility,announcement,seats_locked,locked,lock_actor_id,lock_changed_at,lock_revision;
-- name: RoomState :exec
UPDATE app.live_rooms SET state=$2,closed_at=CASE WHEN $2='closed' THEN clock_timestamp() ELSE closed_at END WHERE id=$1;
-- name: Member :one
SELECT room_id,account_id,role,state,muted,seat,invited_seat,updated_at,hidden,self_seated,private_entry FROM app.live_members WHERE room_id=$1 AND account_id=$2;
-- name: Members :many
SELECT room_id,account_id,role,state,muted,seat,invited_seat,updated_at,hidden,self_seated,private_entry FROM app.live_members WHERE room_id=$1 AND state='active' ORDER BY account_id LIMIT 501;
-- name: JoinMember :one
INSERT INTO app.live_members(room_id,account_id,role,state) VALUES($1,$2,$3,'active') ON CONFLICT(room_id,account_id) DO UPDATE SET state='active',role=EXCLUDED.role,seat=NULL,invited_seat=NULL,muted=false,updated_at=clock_timestamp() WHERE app.live_members.state='left' RETURNING room_id,account_id,role,state,muted,seat,invited_seat,updated_at,hidden,self_seated,private_entry;
-- name: UpdateMember :one
UPDATE app.live_members SET role=$3,state=$4,muted=$5,seat=NULLIF(sqlc.arg(seat)::integer,0),invited_seat=NULLIF(sqlc.arg(invited_seat)::integer,0),updated_at=clock_timestamp() WHERE room_id=$1 AND account_id=$2 RETURNING room_id,account_id,role,state,muted,seat,invited_seat,updated_at,hidden,self_seated,private_entry;
-- name: CloseMembers :exec
UPDATE app.live_members SET state='left',seat=NULL,invited_seat=NULL,updated_at=clock_timestamp() WHERE room_id=$1 AND state='active';
-- name: Enqueue :exec
INSERT INTO app.live_operations(id,room_id,kind,target) VALUES($1,$2,$3,$4);
-- name: Pending :one
SELECT EXISTS(SELECT 1 FROM app.live_operations WHERE room_id=$1 AND state<>'done');
-- name: Claim :one
UPDATE app.live_operations SET state='running',lease_until=clock_timestamp()+interval '30 seconds',lease_token=sqlc.arg(lease_token),attempts=attempts+1 WHERE id=(SELECT id FROM app.live_operations WHERE app.live_operations.room_id=$1 AND state<>'done' ORDER BY sequence LIMIT 1) AND (state='pending' OR lease_until<clock_timestamp()) AND attempts<100 RETURNING id,room_id,kind,target,lease_token;
-- name: Complete :one
UPDATE app.live_operations SET state='done',lease_until=NULL WHERE id=$1 AND lease_token=$2 AND state='running' RETURNING id;
-- name: Retry :exec
UPDATE app.live_operations SET state='pending',lease_until=NULL WHERE id=$1 AND lease_token=$2 AND state='running';
-- name: Existing :one
SELECT fingerprint,result FROM app.live_commands WHERE actor_id=$1 AND kind=$2 AND key=$3;
-- name: Save :exec
INSERT INTO app.live_commands(actor_id,kind,key,fingerprint,result) VALUES($1,$2,$3,$4,sqlc.arg(result)::text::jsonb);
-- name: Event :one
SELECT fingerprint FROM app.live_events WHERE id=$1;
-- name: RecordEvent :exec
INSERT INTO app.live_events(id,fingerprint,event_type,room_id,participant_sid,provider_at) VALUES($1,$2,$3,$4,$5,$6);
-- name: Presence :one
SELECT participant_sid,room_id,account_id,association_id,classification,started_at,ended_at,qualifying,valid_until FROM app.live_presence WHERE participant_sid=$1;
-- name: StartPresence :exec
INSERT INTO app.live_presence(participant_sid,room_id,account_id,association_id,classification,started_at,qualifying) VALUES(sqlc.arg(participant_sid),sqlc.arg(room_id),sqlc.arg(account_id),NULLIF(sqlc.arg(association_id)::text,''),sqlc.arg(classification),sqlc.arg(started_at),sqlc.arg(qualifying)) ON CONFLICT DO NOTHING;
-- name: EndPresence :exec
UPDATE app.live_presence SET ended_at=$2 WHERE participant_sid=$1 AND ended_at IS NULL;
-- name: EndTombstone :exec
INSERT INTO app.live_presence(participant_sid,room_id,account_id,classification,ended_at,qualifying) VALUES($1,$2,$3,'',$4,false) ON CONFLICT DO NOTHING;
-- name: InvalidatePresence :exec
UPDATE app.live_presence SET valid_until=LEAST(COALESCE(valid_until,clock_timestamp()),clock_timestamp()) WHERE room_id=$1 AND account_id=$2 AND ended_at IS NULL;
-- name: InvalidateRoomPresence :exec
UPDATE app.live_presence SET valid_until=LEAST(COALESCE(valid_until,clock_timestamp()),clock_timestamp()) WHERE room_id=$1 AND ended_at IS NULL;
-- name: Activity :many
WITH current_context AS (SELECT c0.agency_id,c0.started_at FROM app.agency_activity_contexts c0 WHERE c0.account_id=sqlc.arg(account_id)::text ORDER BY c0.revision DESC LIMIT 1),
evidence AS (
 SELECT p.participant_sid AS id,p.participant_sid,p.account_id,p.association_id,p.started_at,
 LEAST(p.ended_at,COALESCE(p.valid_until,p.ended_at),(SELECT started_at FROM app.live_media_epoch WHERE singleton)) AS ended_at
 FROM app.live_presence p WHERE p.account_id=sqlc.arg(account_id)::text AND p.qualifying AND p.ended_at IS NOT NULL
 UNION ALL
 SELECT i.id,p.participant_sid,p.account_id,i.association_id,i.started_at,LEAST(i.ended_at,COALESCE(p.valid_until,i.ended_at)) AS ended_at
 FROM app.live_media_intervals i JOIN app.live_presence p ON p.participant_sid=i.participant_sid
 WHERE p.account_id=sqlc.arg(account_id)::text AND p.qualifying
 AND NOT EXISTS(SELECT 1 FROM app.live_events e WHERE e.participant_sid=p.participant_sid AND e.event_type IN ('track_published','track_unpublished','track_muted','track_unmuted','participant_left') AND (e.provider_at>=i.started_at OR e.event_type='participant_left') AND e.provider_at<i.ended_at)
), clipped AS (
 SELECT p.id,p.account_id,GREATEST(p.started_at,a.effective_from,c.started_at)::timestamptz AS started_at,
 LEAST(p.ended_at,COALESCE(a.effective_until,p.ended_at),COALESCE(r.restricted_at,p.ended_at))::timestamptz AS ended_at
 FROM evidence p JOIN app.agency_host_associations a ON a.id=p.association_id JOIN current_context c ON c.agency_id=a.agency_id
 LEFT JOIN LATERAL (SELECT restricted_at FROM app.live_account_restrictions WHERE app.live_account_restrictions.account_id=p.account_id AND restricted_at>=p.started_at AND restricted_at<=p.ended_at ORDER BY restricted_at,id LIMIT 1) r ON true
 WHERE p.started_at>=c.started_at
)
SELECT id AS participant_sid,account_id,started_at,ended_at FROM clipped
WHERE started_at<sqlc.arg(period_end)::timestamptz AND ended_at>sqlc.arg(period_start)::timestamptz AND ended_at>started_at
ORDER BY ended_at,id LIMIT 10001;
-- name: OpenPresence :many
SELECT participant_sid,room_id,account_id FROM app.live_presence WHERE room_id=$1 AND ended_at IS NULL ORDER BY participant_sid LIMIT 501;
-- name: Clock :one
SELECT clock_timestamp()::timestamptz AS now;
-- name: Ready :one
SELECT to_regprocedure('app.prune_expired_comment_outbox(text,integer)') IS NOT NULL AND to_regclass('app.live_comment_events') IS NOT NULL AND to_regclass('app.live_activity_evidence_versions') IS NOT NULL AND to_regclass('app.live_media_observations') IS NOT NULL AND to_regclass('app.live_lock_admissions') IS NOT NULL AND to_regclass('app.live_presence') IS NOT NULL AND to_regclass('app.agencies') IS NOT NULL AND to_regclass('app.live_policies') IS NOT NULL AND to_regclass('app.live_account_restrictions') IS NOT NULL AND to_regclass('app.agency_activity_contexts') IS NOT NULL AND to_regclass('app.live_presence_account_sid') IS NOT NULL AND EXISTS(SELECT 1 FROM pg_catalog.pg_trigger WHERE tgrelid=to_regclass('app.live_presence') AND tgname='live_presence_integrity' AND tgenabled<>'D');
-- name: AbandonPresence :exec
UPDATE app.live_presence SET ended_at=started_at WHERE participant_sid=$1 AND ended_at IS NULL;
-- name: ActiveRooms :many
SELECT room_id FROM app.live_members WHERE account_id=$1 AND state='active' ORDER BY room_id LIMIT 501;
-- name: AgencyHosts :many
SELECT account_id FROM app.agency_host_associations WHERE agency_id=$1 AND effective_until IS NULL ORDER BY account_id LIMIT 501;
-- name: InspectActivity :many
SELECT p.participant_sid,p.room_id,p.account_id,COALESCE(p.association_id,'')::text AS association_id,p.classification,p.started_at,p.ended_at,p.valid_until,r.restricted_at FROM app.live_presence p LEFT JOIN LATERAL (SELECT restricted_at FROM app.live_account_restrictions WHERE account_id=p.account_id AND restricted_at>=p.started_at AND (p.ended_at IS NULL OR restricted_at<=p.ended_at) ORDER BY restricted_at,id LIMIT 1) r ON true WHERE p.account_id=$1 AND p.participant_sid>$2 ORDER BY p.participant_sid LIMIT $3;
-- name: AffectedMembers :many
SELECT m.room_id,m.account_id FROM app.live_members m JOIN app.agency_host_associations a ON a.account_id=m.account_id AND a.effective_until IS NULL WHERE (a.account_id=sqlc.arg(account_id)::text OR a.agency_id=sqlc.arg(agency_id)::text) AND m.state='active' ORDER BY m.room_id,m.account_id LIMIT 501;
-- name: EnqueueMembers :copyfrom
INSERT INTO app.live_operations(id,room_id,kind,target) VALUES($1,$2,$3,$4);
-- name: InvalidateMembers :exec
UPDATE app.live_presence SET valid_until=LEAST(COALESCE(valid_until,clock_timestamp()),clock_timestamp()) WHERE account_id=ANY($1::text[]) AND ended_at IS NULL;
-- name: AccountActive :one
SELECT status='active' FROM app.identity_accounts WHERE id=$1;

-- name: BindProviderSID :one
UPDATE app.live_rooms SET provider_sid=$2 WHERE id=$1 AND (provider_sid='' OR provider_sid=$2) RETURNING provider_sid;

-- name: LatestLivePolicy :one
SELECT id,config,created_at FROM app.live_policies ORDER BY revision DESC LIMIT 1;
-- name: PublishLivePolicy :one
INSERT INTO app.live_policies(id,previous_id,actor_id,config) VALUES($1,$2,$3,sqlc.arg(config)::text::jsonb) RETURNING created_at;
-- name: AllAffectedMembers :many
SELECT room_id,account_id FROM app.live_members WHERE state='active' AND (role IN ('host','co_host') OR seat IS NOT NULL) ORDER BY room_id,account_id LIMIT 501;
-- name: HistoricalAssociation :one
SELECT id,account_id,agency_id,classification,effective_from,effective_until FROM app.agency_host_associations WHERE id=$1;
-- name: OperationPreview :many
SELECT id,kind,target,state,attempts,lease_until FROM app.live_operations WHERE room_id=$1 AND state<>'done' ORDER BY sequence LIMIT 51;
-- name: ResetExhausted :exec
UPDATE app.live_operations SET attempts=0,state='pending',lease_until=NULL,lease_token='' WHERE id=(SELECT id FROM app.live_operations WHERE app.live_operations.room_id=$1 AND attempts>=100 AND (state='pending' OR lease_until<clock_timestamp()) ORDER BY sequence LIMIT 1);
-- name: RecordRestriction :exec
INSERT INTO app.live_account_restrictions(id,account_id) VALUES($1,$2);
-- name: LeaveRestrictedRooms :exec
UPDATE app.live_members SET state='left',seat=NULL,invited_seat=NULL,updated_at=clock_timestamp() WHERE account_id=sqlc.arg(account_id) AND room_id=ANY(sqlc.arg(room_ids)::text[]) AND state='active';
-- name: RestrictionHistory :many
SELECT id,restricted_at FROM app.live_account_restrictions WHERE account_id=$1 ORDER BY restricted_at,id LIMIT 100;

-- name: AbandonPresences :exec
UPDATE app.live_presence SET ended_at=started_at WHERE participant_sid=ANY($1::text[]) AND ended_at IS NULL;

-- name: DesiredParticipant :one
SELECT m.room_id,m.account_id,m.role,m.state,m.muted,m.seat,m.invited_seat,m.updated_at,m.hidden,m.self_seated,m.private_entry,
 COALESCE(a.classification,'')::text AS classification,
 COALESCE(g.status='active',false)::boolean AS agency_active,
 (i.status='active')::boolean AS account_active
FROM app.live_members m JOIN app.identity_accounts i ON i.id=m.account_id
LEFT JOIN app.agency_host_associations a ON a.account_id=m.account_id AND a.effective_until IS NULL AND a.effective_from<=clock_timestamp()
LEFT JOIN app.agencies g ON g.id=a.agency_id
WHERE m.room_id=$1 AND m.account_id=$2;

-- name: GiftPresence :many
SELECT DISTINCT p.account_id FROM app.live_presence p WHERE p.room_id=$1 AND p.started_at IS NOT NULL AND p.ended_at IS NULL AND p.valid_until IS NULL AND (p.account_id=sqlc.arg(sender)::text OR p.account_id=sqlc.arg(recipient)::text AND p.qualifying AND p.association_id=(SELECT id FROM app.agency_host_associations WHERE account_id=sqlc.arg(recipient)::text AND effective_until IS NULL AND effective_from<=clock_timestamp())) LIMIT 2;

-- name: LiveRestricted :one
SELECT EXISTS(SELECT 1 FROM app.live_global_bans WHERE account_id=$1 AND active);
-- name: SetLiveBan :exec
INSERT INTO app.live_global_bans(account_id,active) VALUES($1,$2) ON CONFLICT(account_id) DO UPDATE SET active=EXCLUDED.active,updated_at=clock_timestamp();
-- name: MemberFlags :exec
UPDATE app.live_members SET hidden=$3,self_seated=$4,private_entry=$5 WHERE room_id=$1 AND account_id=$2;
-- name: RoomSettings :exec
UPDATE app.live_rooms SET title=$2,announcement=$3,visibility=$4,seats_locked=$5 WHERE id=$1;
-- name: DiscoveryClock :one
SELECT clock_timestamp()::timestamptz AS now,h.revision,LEAST(clock_timestamp()+interval '30 seconds',
 COALESCE((SELECT min(e.expires_at) FROM app.package_entitlements e WHERE e.expires_at>clock_timestamp() AND e.expires_at<=clock_timestamp()+interval '30 seconds' AND EXISTS(SELECT 1 FROM app.live_rooms r WHERE r.owner_id=e.account_id AND r.state='open' AND r.visibility='public')),'infinity'::timestamptz),
 COALESCE((SELECT min(e.starts_at) FROM app.package_entitlements e WHERE e.starts_at>clock_timestamp() AND e.starts_at<=clock_timestamp()+interval '30 seconds' AND EXISTS(SELECT 1 FROM app.live_rooms r WHERE r.owner_id=e.account_id AND r.state='open' AND r.visibility='public')),'infinity'::timestamptz),
 COALESCE((SELECT min(o.expires_at) FROM app.access_overrides o WHERE o.account_id=sqlc.arg(actor)::text AND o.action='room.enter' AND o.expires_at>clock_timestamp()),'infinity'::timestamptz))::timestamptz AS expires_at FROM app.live_discovery_head h WHERE singleton;
-- name: CreateListSnapshot :exec
INSERT INTO app.live_list_snapshots(id,actor_id,revision,expires_at) VALUES($1,$2,$3,$4);
-- name: ListSnapshot :one
SELECT id,actor_id,revision,expires_at FROM app.live_list_snapshots WHERE id=$1 AND actor_id=$2 AND expires_at>clock_timestamp();
-- name: PruneListSnapshots :exec
DELETE FROM app.live_list_snapshots WHERE id IN(SELECT id FROM app.live_list_snapshots WHERE expires_at<=clock_timestamp() ORDER BY expires_at,id LIMIT 100);
-- name: ActorListSnapshots :one
SELECT count(*) FROM (SELECT id FROM app.live_list_snapshots WHERE actor_id=$1 AND expires_at>clock_timestamp() LIMIT 6) bounded;
-- name: Discovery :many
WITH eligible AS (
 SELECT r.id,r.session_id,r.owner_id,r.kind,r.title,r.state,r.capacity,r.seats,r.created_at,r.closed_at,r.visibility,r.announcement,r.seats_locked,r.locked,r.lock_actor_id,r.lock_changed_at,r.lock_revision,COALESCE(max(v.listing_priority),0)::integer AS listing_priority
 FROM app.live_rooms r JOIN app.identity_accounts a ON a.id=r.owner_id AND a.status='active'
 LEFT JOIN app.package_entitlements e ON e.account_id=r.owner_id AND e.starts_at<=sqlc.arg(as_of)::timestamptz AND e.expires_at>sqlc.arg(as_of)::timestamptz AND NOT EXISTS(SELECT 1 FROM app.package_revocations x WHERE x.entitlement_id=e.id)
 LEFT JOIN app.package_catalog p ON p.id=e.package_id LEFT JOIN app.package_versions v ON v.id=p.current_version AND v.active
 WHERE r.state='open' AND r.visibility='public' AND EXISTS(SELECT 1 FROM app.live_members host WHERE host.room_id=r.id AND host.account_id=r.owner_id AND host.role='host' AND host.state='active')
 AND NOT EXISTS(SELECT 1 FROM app.live_global_bans b WHERE b.active AND b.account_id IN (r.owner_id,sqlc.arg(actor)::text))
 AND NOT EXISTS(SELECT 1 FROM app.live_members m WHERE m.room_id=r.id AND m.account_id=sqlc.arg(actor)::text AND m.state IN ('banned','kicked'))
 AND NOT EXISTS(SELECT 1 FROM app.access_overrides o WHERE o.account_id=sqlc.arg(actor)::text AND o.room_id IN ('',r.id) AND o.action='room.enter' AND NOT o.allowed AND o.expires_at>sqlc.arg(as_of)::timestamptz)
 GROUP BY r.id
)
SELECT * FROM eligible WHERE sqlc.arg(first_page)::boolean OR listing_priority<sqlc.arg(priority)::integer OR listing_priority=sqlc.arg(priority)::integer AND id>sqlc.arg(cursor)::text ORDER BY listing_priority DESC,id LIMIT sqlc.arg(page_limit);
-- name: PendingRoomIDs :many
WITH candidates AS(SELECT o.room_id,o.sequence FROM app.live_operations o WHERE o.state<>'done' AND o.attempts<100 AND NOT EXISTS(SELECT 1 FROM app.live_operations x WHERE x.room_id=o.room_id AND x.state<>'done' AND x.attempts>=100) ORDER BY o.sequence LIMIT 100) SELECT room_id FROM candidates GROUP BY room_id ORDER BY min(sequence),room_id LIMIT 10;
-- name: CapabilityMembers :many
SELECT room_id,account_id,hidden,self_seated,private_entry FROM app.live_members WHERE state='active' AND (hidden OR self_seated OR private_entry) AND (room_id,account_id)>(sqlc.arg(room_id)::text,sqlc.arg(account_id)::text) ORDER BY room_id,account_id LIMIT 10;
-- name: RoomHistory :many
SELECT id,actor,action,reason,occurred_at FROM app.access_audit WHERE target=$1 AND id>$2 ORDER BY id LIMIT sqlc.arg(page_limit);

-- name: DiscoveryStillValid :one
SELECT revision=$1 AND clock_timestamp()<$2::timestamptz AS valid FROM app.live_discovery_head WHERE singleton;
-- name: InvalidateScopedParticipation :exec
UPDATE app.live_presence SET valid_until=LEAST(COALESCE(valid_until,clock_timestamp()),clock_timestamp()) WHERE account_id=$1 AND room_id=ANY($2::text[]) AND ended_at IS NULL;

-- name: SetRoomLock :one
UPDATE app.live_rooms SET locked=$2,lock_actor_id=$3,lock_changed_at=clock_timestamp(),lock_revision=lock_revision+1 WHERE id=$1 RETURNING id,session_id,provider_sid,owner_id,kind,title,state,capacity,seats,created_at,closed_at,visibility,announcement,seats_locked,locked,lock_actor_id,lock_changed_at,lock_revision;
-- name: FreezeAdmissions :exec
INSERT INTO app.live_lock_admissions(room_id,revision,participant_sid)
SELECT p.room_id,sqlc.arg(revision),p.participant_sid FROM app.live_presence p JOIN app.live_members m ON m.room_id=p.room_id AND m.account_id=p.account_id WHERE p.room_id=$1 AND p.ended_at IS NULL AND p.started_at IS NOT NULL AND m.state='active';
-- name: AdmittedSID :one
SELECT EXISTS(SELECT 1 FROM app.live_lock_admissions WHERE room_id=$1 AND revision=$2 AND participant_sid=$3);
-- name: MemberConnected :one
SELECT EXISTS(SELECT 1 FROM app.live_presence p JOIN app.live_lock_admissions a ON a.participant_sid=p.participant_sid AND a.room_id=p.room_id WHERE p.room_id=$1 AND p.account_id=$2 AND p.ended_at IS NULL AND a.revision=$3);
-- name: LastMediaObservation :one
SELECT * FROM app.live_media_observations WHERE participant_sid=$1 ORDER BY observed_at DESC LIMIT 1;
-- name: ObserveMedia :exec
INSERT INTO app.live_media_observations(id,participant_sid,association_id,policy_id,observed_at,signature,violation_since,enforced) VALUES($1,$2,$3,$4,$5,$6,$7,$8);
-- name: RecordMediaInterval :exec
INSERT INTO app.live_media_intervals(id,participant_sid,association_id,policy_id,started_at,ended_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING;
-- name: MediaRoomPage :many
SELECT id FROM app.live_rooms WHERE state='open' AND id>$1 ORDER BY id LIMIT 10;

-- name: OwnMediaStatus :one
SELECT o.observed_at,o.signature,o.violation_since,o.enforced,o.policy_id FROM app.live_media_observations o JOIN app.live_presence p ON p.participant_sid=o.participant_sid WHERE p.room_id=$1 AND p.account_id=$2 AND p.ended_at IS NULL AND p.valid_until IS NULL ORDER BY o.observed_at DESC LIMIT 1;

-- name: DailyActivity :many
WITH current_context AS (SELECT c0.agency_id,c0.started_at FROM app.agency_activity_contexts c0 WHERE c0.account_id=sqlc.arg(account_id)::text ORDER BY c0.revision DESC LIMIT 1),
evidence AS (
 SELECT p.participant_sid AS id,p.participant_sid,p.account_id,p.association_id,p.started_at,
 LEAST(p.ended_at,COALESCE(p.valid_until,p.ended_at),(SELECT started_at FROM app.live_media_epoch WHERE singleton)) AS ended_at
 FROM app.live_presence p WHERE p.account_id=sqlc.arg(account_id)::text AND p.qualifying AND p.ended_at IS NOT NULL AND p.started_at<sqlc.arg(period_end)::timestamptz AND p.ended_at>sqlc.arg(period_start)::timestamptz
 UNION ALL
 SELECT i.id,p.participant_sid,p.account_id,i.association_id,i.started_at,LEAST(i.ended_at,COALESCE(p.valid_until,i.ended_at)) AS ended_at
 FROM app.live_media_intervals i JOIN app.live_presence p ON p.participant_sid=i.participant_sid
 WHERE p.account_id=sqlc.arg(account_id)::text AND p.qualifying AND i.started_at<sqlc.arg(period_end)::timestamptz AND i.ended_at>sqlc.arg(period_start)::timestamptz
 AND NOT EXISTS(SELECT 1 FROM app.live_events e WHERE e.participant_sid=p.participant_sid AND e.event_type IN ('track_published','track_unpublished','track_muted','track_unmuted','participant_left') AND (e.provider_at>=i.started_at OR e.event_type='participant_left') AND e.provider_at<i.ended_at)
), clipped AS (
 SELECT p.id,p.account_id,GREATEST(p.started_at,a.effective_from,c.started_at)::timestamptz AS started_at,
 LEAST(p.ended_at,COALESCE(a.effective_until,p.ended_at),COALESCE(r.restricted_at,p.ended_at))::timestamptz AS ended_at
 FROM evidence p JOIN app.agency_host_associations a ON a.id=p.association_id JOIN current_context c ON c.agency_id=a.agency_id
 LEFT JOIN LATERAL (SELECT restricted_at FROM app.live_account_restrictions WHERE app.live_account_restrictions.account_id=p.account_id AND restricted_at>=p.started_at AND restricted_at<=p.ended_at ORDER BY restricted_at,id LIMIT 1) r ON true
 WHERE p.started_at>=c.started_at
), windows AS (
 SELECT unnest(sqlc.arg(dates)::text[]) AS date,unnest(sqlc.arg(starts)::timestamptz[]) AS started_at,unnest(sqlc.arg(ends)::timestamptz[]) AS ended_at
), merged AS (
 SELECT w.date,range_agg(tstzrange(GREATEST(c.started_at,w.started_at),LEAST(c.ended_at,w.ended_at),'[)')) AS ranges
 FROM windows w JOIN clipped c ON c.started_at<w.ended_at AND c.ended_at>w.started_at AND c.ended_at>c.started_at
 GROUP BY w.date
)
SELECT m.date::text AS date,(sum(extract(epoch FROM upper(r)-lower(r)))*1000000)::bigint AS microseconds FROM merged m CROSS JOIN LATERAL unnest(m.ranges) r GROUP BY m.date ORDER BY m.date;
-- name: ActivityRevision :one
SELECT COALESCE((SELECT revision FROM app.live_activity_evidence_versions WHERE account_id=$1),0)::bigint AS revision;

-- name: FrozenSIDs :many
SELECT participant_sid FROM app.live_lock_admissions WHERE room_id=$1 AND revision=$2 ORDER BY participant_sid LIMIT 501;
-- name: MediaCandidates :many
SELECT p.* FROM app.live_presence p
JOIN app.live_members m ON m.room_id=p.room_id AND m.account_id=p.account_id AND m.state='active' AND NOT m.muted AND NOT m.hidden
JOIN app.agency_host_associations a ON a.id=p.association_id AND a.account_id=p.account_id AND a.effective_until IS NULL AND a.effective_from<=clock_timestamp()
JOIN app.agencies g ON g.id=a.agency_id AND g.status='active'
JOIN app.identity_accounts i ON i.id=p.account_id AND i.status='active'
WHERE p.room_id=$1 AND p.qualifying AND p.ended_at IS NULL AND p.valid_until IS NULL AND p.started_at IS NOT NULL
AND NOT EXISTS(SELECT 1 FROM app.live_global_bans b WHERE b.account_id=p.account_id AND b.active)
AND (m.role IN ('host','co_host') OR m.seat IS NOT NULL)
ORDER BY p.participant_sid LIMIT 501;
-- name: RoomMediaObservations :many
SELECT DISTINCT ON(o.participant_sid) o.* FROM app.live_media_observations o JOIN app.live_presence p ON p.participant_sid=o.participant_sid WHERE p.room_id=$1 AND p.ended_at IS NULL ORDER BY o.participant_sid,o.observed_at DESC LIMIT 501;
-- name: ObserveMediaBatch :copyfrom
INSERT INTO app.live_media_observations(id,participant_sid,association_id,policy_id,observed_at,signature,violation_since,enforced) VALUES($1,$2,$3,$4,$5,$6,$7,$8);
-- name: RecordMediaIntervals :copyfrom
INSERT INTO app.live_media_intervals(id,participant_sid,association_id,policy_id,started_at,ended_at) VALUES($1,$2,$3,$4,$5,$6);
