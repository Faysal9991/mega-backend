-- +goose Up
-- +goose StatementBegin
-- Runtime intentionally has no blanket outbox DELETE privilege. This narrow
-- definer permits only expired nonfinancial comment events, never live leases.
CREATE FUNCTION app.prune_expired_comment_outbox(target_room text,max_rows integer) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF max_rows<1 OR max_rows>10000 THEN RAISE EXCEPTION 'invalid comment cleanup bound';END IF;
 DELETE FROM app.delivery_outbox WHERE id IN(
  SELECT o.id FROM app.delivery_outbox o WHERE o.topic='room_comment'
   AND o.created_at<statement_timestamp()-interval '24 hours'
   AND (o.state<>'running' OR o.lease_until<statement_timestamp())
   AND (target_room IS NULL OR EXISTS(SELECT 1 FROM app.live_comment_events e WHERE e.id=o.aggregate_id AND e.room_id=target_room))
  ORDER BY o.created_at,o.id LIMIT max_rows);
END $$;
REVOKE ALL ON FUNCTION app.prune_expired_comment_outbox(text,integer) FROM PUBLIC;
DO $$ DECLARE r text:=current_database()||'_app';BEGIN
 EXECUTE format('GRANT EXECUTE ON FUNCTION app.prune_expired_comment_outbox(text,integer) TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM app.live_comment_events) OR EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic='room_comment') THEN RAISE EXCEPTION 'comment helper rollback requires reviewed retained-data recovery';END IF;END $$;
DROP FUNCTION app.prune_expired_comment_outbox(text,integer);
-- +goose StatementEnd
