-- +goose Up
CREATE TABLE app.live_activity_evidence_versions (
 account_id text PRIMARY KEY REFERENCES app.identity_accounts(id) ON DELETE CASCADE,
 revision bigint NOT NULL CHECK(revision>0)
);
-- +goose StatementBegin
CREATE FUNCTION app.live_activity_changed() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a text; sid text;
BEGIN
 IF TG_TABLE_NAME IN ('live_events','live_media_intervals') THEN
  IF TG_OP='DELETE' THEN sid:=OLD.participant_sid; ELSE sid:=NEW.participant_sid; END IF;
  SELECT account_id INTO a FROM app.live_presence WHERE participant_sid=sid;
 ELSE
  IF TG_OP='DELETE' THEN a:=OLD.account_id; ELSE a:=NEW.account_id; END IF;
 END IF;
 IF a IS NOT NULL THEN
  INSERT INTO app.live_activity_evidence_versions(account_id,revision) VALUES(a,1)
  ON CONFLICT(account_id) DO UPDATE SET revision=app.live_activity_evidence_versions.revision+1;
 END IF;
 RETURN NULL;
END $$;
DO $$ DECLARE t text; r text:=current_database()||'_app'; BEGIN
 FOREACH t IN ARRAY ARRAY['live_events','live_presence','live_media_intervals','agency_host_associations','agency_activity_contexts','live_account_restrictions'] LOOP
  EXECUTE format('CREATE TRIGGER activity_evidence_revision AFTER INSERT OR UPDATE OR DELETE ON app.%I FOR EACH ROW EXECUTE FUNCTION app.live_activity_changed()',t);
 END LOOP;
 EXECUTE format('GRANT SELECT,INSERT,UPDATE(revision) ON app.live_activity_evidence_versions TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM app.live_activity_evidence_versions) THEN RAISE EXCEPTION 'activity revision rollback requires reviewed retained-data recovery'; END IF;
END $$;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['live_events','live_presence','live_media_intervals','agency_host_associations','agency_activity_contexts','live_account_restrictions'] LOOP
  EXECUTE format('DROP TRIGGER activity_evidence_revision ON app.%I',t);
 END LOOP;
END $$;
-- +goose StatementEnd
DROP FUNCTION app.live_activity_changed();
DROP TABLE app.live_activity_evidence_versions;
