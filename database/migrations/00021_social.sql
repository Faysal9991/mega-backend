-- +goose Up
-- +goose StatementBegin
CREATE TABLE app.social_privacy(account_id text PRIMARY KEY REFERENCES app.identity_accounts(id) ON DELETE CASCADE,friend_requests text NOT NULL DEFAULT 'nobody' CHECK(friend_requests IN('nobody','everyone')),presence text NOT NULL DEFAULT 'nobody' CHECK(presence IN('nobody','friends')));
CREATE TABLE app.social_pairs(low_id text NOT NULL REFERENCES app.identity_accounts(id) ON DELETE CASCADE,high_id text NOT NULL REFERENCES app.identity_accounts(id) ON DELETE CASCADE,request_id text NOT NULL,requester text NOT NULL,state text NOT NULL CHECK(state IN('pending','accepted','rejected','cancelled','removed')),PRIMARY KEY(low_id,high_id),UNIQUE(request_id),CHECK(low_id<high_id),CHECK(requester IN(low_id,high_id)));
CREATE TABLE app.social_edges(owner_id text NOT NULL REFERENCES app.identity_accounts(id) ON DELETE CASCADE,kind text NOT NULL CHECK(kind IN('friend','incoming','outgoing','following','follower','block')),peer_id text NOT NULL REFERENCES app.identity_accounts(id) ON DELETE CASCADE,PRIMARY KEY(owner_id,kind,peer_id),CHECK(owner_id<>peer_id));
CREATE TABLE app.social_counts(account_id text PRIMARY KEY REFERENCES app.identity_accounts(id) ON DELETE CASCADE,followers bigint NOT NULL DEFAULT 0 CHECK(followers>=0),following bigint NOT NULL DEFAULT 0 CHECK(following>=0));
CREATE TABLE app.social_block_history(id text PRIMARY KEY,actor_id text NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),target_id text NOT NULL CHECK(target_id ~ '^[0-9a-f]{32}$'),blocked boolean NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE INDEX social_block_audit ON app.social_block_history(actor_id,created_at,id);
CREATE TABLE app.social_commands(actor_id text NOT NULL REFERENCES app.identity_accounts(id) ON DELETE CASCADE,key text NOT NULL CHECK(length(key) BETWEEN 1 AND 64),fingerprint text NOT NULL,result jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(actor_id,key));
CREATE FUNCTION app.social_count_edge() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e app.social_edges; delta integer;
BEGIN
 IF TG_OP='INSERT' THEN e:=NEW;delta:=1;ELSE e:=OLD;delta:=-1;END IF;
 IF e.kind IN('following','follower') AND EXISTS(SELECT 1 FROM app.identity_accounts WHERE id=e.owner_id) THEN
 INSERT INTO app.social_counts(account_id) VALUES(e.owner_id) ON CONFLICT DO NOTHING;
 UPDATE app.social_counts SET followers=followers+CASE WHEN e.kind='follower' THEN delta ELSE 0 END,following=following+CASE WHEN e.kind='following' THEN delta ELSE 0 END WHERE account_id=e.owner_id;
 END IF;RETURN NULL;
END $$;
CREATE TRIGGER social_count AFTER INSERT OR DELETE ON app.social_edges FOR EACH ROW EXECUTE FUNCTION app.social_count_edge();
-- Social kinds use account_event preference and existing generic offline payload.
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled','friend_request_received','friend_request_accepted'));
CREATE FUNCTION app.social_suppress_notifications(actor text,target text) RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 UPDATE app.notifications SET expires_at=clock_timestamp() WHERE kind IN('friend_request_received','friend_request_accepted','room_invitation') AND ((account_id=actor AND payload->>'actor_id'=target) OR (account_id=target AND payload->>'actor_id'=actor));
$$;
REVOKE ALL ON FUNCTION app.social_suppress_notifications(text,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION app.social_count_edge() FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON app.social_privacy,app.social_pairs,app.social_edges TO %I',r);
 EXECUTE format('GRANT EXECUTE ON FUNCTION app.social_suppress_notifications(text,text) TO %I',r);
 EXECUTE format('GRANT SELECT ON app.social_counts TO %I',r);
 EXECUTE format('GRANT SELECT,INSERT ON app.social_block_history,app.social_commands TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.social_commands) OR EXISTS(SELECT 1 FROM app.social_block_history) OR EXISTS(SELECT 1 FROM app.social_edges) OR EXISTS(SELECT 1 FROM app.social_pairs) OR EXISTS(SELECT 1 FROM app.social_privacy) OR EXISTS(SELECT 1 FROM app.notifications WHERE kind IN('friend_request_received','friend_request_accepted')) THEN RAISE EXCEPTION 'social rollback requires reviewed retained-data recovery';END IF;END $$;
DROP TABLE app.social_commands,app.social_block_history,app.social_edges,app.social_counts,app.social_pairs,app.social_privacy;
DROP FUNCTION app.social_count_edge(),app.social_suppress_notifications(text,text);
ALTER TABLE app.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN('gift_received','agency_decision','account_event','room_invitation','admin_announcement','package_granted','package_extended','package_revoked','package_updated','withdrawal_approved','withdrawal_rejected','withdrawal_cancelled'));
-- +goose StatementEnd
