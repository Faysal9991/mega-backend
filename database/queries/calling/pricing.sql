-- name: PricingReady :one
SELECT count(*)=1 AS ready FROM unnest(ARRAY['app.call_payment_intents']) AS names(name) WHERE to_regclass(name) IS NOT NULL;
-- name: CurrentPrice :one
SELECT v.* FROM app.call_price_heads h JOIN app.call_price_versions v ON v.id=h.version_id WHERE h.call_type=$1;
-- name: LockPrice :one
SELECT v.* FROM app.call_price_heads h JOIN app.call_price_versions v ON v.id=h.version_id WHERE h.call_type=$1 FOR SHARE OF h;
-- name: WritePrice :one
SELECT v.* FROM app.call_price_heads h JOIN app.call_price_versions v ON v.id=h.version_id WHERE h.call_type=$1 FOR UPDATE OF h;
-- name: Price :one
SELECT * FROM app.call_price_versions WHERE id=$1;
-- name: PriceHistory :many
SELECT * FROM app.call_price_versions WHERE call_type=$1 AND revision<=sqlc.arg(before_revision)::bigint ORDER BY revision DESC LIMIT sqlc.arg(page_limit);
-- name: InsertPrice :one
INSERT INTO app.call_price_versions(id,call_type,revision,previous_id,rate,charges_requested,actor_id,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;
-- name: HeadPrice :exec
UPDATE app.call_price_heads SET version_id=$2 WHERE call_type=$1;
-- name: PriceCommand :one
SELECT * FROM app.call_price_commands WHERE actor_id=$1 AND key=$2;
-- name: SavePriceCommand :exec
INSERT INTO app.call_price_commands(actor_id,key,fingerprint,version_id) VALUES($1,$2,$3,$4);
-- name: QuoteCommand :one
SELECT * FROM app.call_price_quotes WHERE actor_id=$1 AND key=$2;
-- name: PriceQuote :one
SELECT * FROM app.call_price_quotes WHERE id=$1 AND actor_id=$2;
-- name: SaveQuote :one
INSERT INTO app.call_price_quotes(id,actor_id,session_id,conversation_id,call_type,version_id,key,fingerprint,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING *;
-- name: QuoteUsed :one
SELECT EXISTS(SELECT 1 FROM app.call_billing_snapshots WHERE quote_id=$1);
-- name: BillingSnapshot :one
SELECT * FROM app.call_billing_snapshots WHERE call_id=$1;
-- name: SaveBillingSnapshot :exec
INSERT INTO app.call_billing_snapshots(call_id,version_id,quote_id) VALUES($1,$2,sqlc.narg(quote_id));
-- name: BillingReceipt :one
SELECT * FROM app.call_billing_receipts WHERE call_id=$1;
-- name: SaveBillingReceipt :execrows
INSERT INTO app.call_billing_receipts(call_id,revision,call_revision,state,gate_reason,evidence_state,observed_ms) VALUES($1,1,$2,$3,$4,$5,$6) ON CONFLICT(call_id) DO UPDATE SET revision=app.call_billing_receipts.revision+1,call_revision=excluded.call_revision,state=excluded.state,gate_reason=excluded.gate_reason,evidence_state=excluded.evidence_state,observed_ms=excluded.observed_ms,updated_at=clock_timestamp() WHERE app.call_billing_receipts.call_revision<excluded.call_revision;
-- name: BillingGap :one
SELECT EXISTS(SELECT 1 FROM app.private_call_events WHERE call_id=$1 AND state='reconnecting');
-- name: BillingEvent :exec
INSERT INTO app.call_billing_events(id,call_id,revision,state,gate_reason,evidence_state,call_revision) VALUES($1,$2,$3,$4,$5,$6,$7);
-- name: BillingNotify :exec
INSERT INTO app.notifications(id,account_id,kind,reference,payload) VALUES($1,$2,'call_billing',$3,jsonb_build_object('call_id',sqlc.arg(call_id)::text,'receipt_revision',sqlc.arg(receipt_revision)::bigint,'state',sqlc.arg(state)::text));
-- name: PaymentIntent :one
SELECT * FROM app.call_payment_intents WHERE actor_id=$1 AND key=$2;
-- name: SavePaymentIntent :one
INSERT INTO app.call_payment_intents(id,actor_id,call_id,action,key,fingerprint,state) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING *;
