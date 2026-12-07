-- name: Initialize :exec
INSERT INTO app.wallet_accounts(id,owner_id,kind) VALUES('user:'||sqlc.arg(account_id)::text,sqlc.arg(account_id),'user'),('held:'||sqlc.arg(account_id)::text,sqlc.arg(account_id),'held') ON CONFLICT(id) DO NOTHING;
-- name: Wallet :one
SELECT u.balance AS available,h.balance AS held FROM app.wallet_accounts u JOIN app.wallet_accounts h ON h.owner_id=u.owner_id AND h.kind='held' WHERE u.owner_id=$1 AND u.kind='user';
-- name: AccountBalance :one
SELECT balance FROM app.wallet_accounts WHERE id=$1;
-- name: Post :exec
SELECT app.wallet_post($1::text,$2::text[],$3::bigint[]);
-- name: Operation :one
SELECT id,kind,actor_id,target_id,amount,fee,COALESCE(policy_id,'')::text AS policy_id,reference,created_at,policy_snapshot FROM app.wallet_operations WHERE id=$1;
-- name: InsertOperation :exec
INSERT INTO app.wallet_operations(id,kind,actor_id,target_id,idempotency_key,fingerprint,amount,fee,policy_id,policy_snapshot,reference,created_at) VALUES(sqlc.arg(id),sqlc.arg(kind),sqlc.arg(actor_id),sqlc.arg(target_id),sqlc.arg(idempotency_key),sqlc.arg(fingerprint),sqlc.arg(amount),sqlc.arg(fee),NULLIF(sqlc.arg(policy_id)::text,''),sqlc.arg(policy_snapshot)::text::jsonb,sqlc.arg(reference),sqlc.arg(created_at));
-- name: Entries :many
SELECT account_id,delta FROM app.wallet_entries WHERE operation_id=$1 ORDER BY account_id;
-- name: History :many
SELECT DISTINCT o.id,o.kind,o.actor_id,o.target_id,o.amount,o.fee,COALESCE(o.policy_id,'')::text AS policy_id,o.reference,o.created_at FROM app.wallet_operations o JOIN app.wallet_entries e ON e.operation_id=o.id JOIN app.wallet_accounts a ON a.id=e.account_id WHERE a.owner_id=sqlc.arg(account_id) AND o.id>sqlc.arg(cursor) AND (sqlc.arg(kind)::text='' OR o.kind=sqlc.arg(kind)) ORDER BY o.id LIMIT sqlc.arg(page_limit);
-- name: PeriodTotal :one
SELECT COALESCE(sum(amount),0)::text AS total FROM app.wallet_operations WHERE actor_id=$1 AND kind=$2 AND created_at >= $3 AND created_at<$4;
-- name: ActivePolicy :one
SELECT id,config FROM app.economy_policies WHERE kind=$1 AND scope=$2 AND effective_at<=clock_timestamp() ORDER BY effective_at DESC,revision DESC LIMIT 1;
-- name: LatestPolicy :one
SELECT id,effective_at FROM app.economy_policies WHERE kind=$1 AND scope=$2 ORDER BY revision DESC LIMIT 1;
-- name: InsertPolicy :exec
INSERT INTO app.economy_policies(id,kind,scope,previous_id,effective_at,actor_id,config) VALUES(sqlc.arg(id),sqlc.arg(kind),sqlc.arg(scope),NULLIF(sqlc.arg(previous_id)::text,''),sqlc.arg(effective_at),sqlc.arg(actor_id),sqlc.arg(config)::text::jsonb);
-- name: Policies :many
SELECT config FROM app.economy_policies WHERE id>$1 ORDER BY id LIMIT $2;
-- name: CurrentAssociation :one
SELECT id,account_id,agency_id,classification,effective_from,effective_until FROM app.agency_host_associations WHERE account_id=$1 AND effective_from<=clock_timestamp() AND (effective_until IS NULL OR effective_until>clock_timestamp()) ORDER BY effective_from DESC,id DESC LIMIT 1;
-- name: AssociationHistory :many
SELECT id,account_id,agency_id,classification,effective_from,effective_until FROM app.agency_host_associations WHERE account_id=$1 AND id>$2 ORDER BY id LIMIT $3;
-- name: InsertWithdrawal :exec
INSERT INTO app.wallet_withdrawals(id,account_id,reserve_operation_id,amount,fee,reserved,policy_id,eligibility_snapshot,state) VALUES(sqlc.arg(id),sqlc.arg(account_id),sqlc.arg(reserve_operation_id),sqlc.arg(amount),sqlc.arg(fee),sqlc.arg(reserved),sqlc.arg(policy_id),sqlc.arg(eligibility_snapshot)::text::jsonb,'pending');
-- name: Withdrawal :one
SELECT w.id,w.account_id,w.amount,w.fee,w.reserved,w.policy_id,w.state,w.created_at,coalesce(r.method_snapshot,'null'::jsonb) AS method_snapshot,coalesce(r.masked_details,'{}'::jsonb) AS masked_details FROM app.wallet_withdrawals w LEFT JOIN app.withdrawal_receiver_snapshots r ON r.withdrawal_id=w.id WHERE w.id=$1 FOR UPDATE OF w;
-- name: Withdrawals :many
SELECT w.id,w.account_id,w.amount,w.fee,w.reserved,w.policy_id,w.state,w.created_at,coalesce(r.method_snapshot,'null'::jsonb) AS method_snapshot,coalesce(r.masked_details,'{}'::jsonb) AS masked_details FROM app.wallet_withdrawals w LEFT JOIN app.withdrawal_receiver_snapshots r ON r.withdrawal_id=w.id WHERE (sqlc.arg(account_id)::text='' OR w.account_id=sqlc.arg(account_id)) AND w.id>sqlc.arg(cursor)::text ORDER BY w.id LIMIT sqlc.arg(page_limit);
-- name: Transition :exec
UPDATE app.wallet_withdrawals SET state=$2 WHERE id=$1;
-- name: InsertWithdrawalEvent :exec
INSERT INTO app.wallet_withdrawal_events(id,withdrawal_id,actor_id,action,resulting_state,idempotency_key,fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7);
-- name: Reconcile :many
SELECT a.id,a.balance,COALESCE(sum(e.delta),0)::text AS ledger_balance FROM app.wallet_accounts a LEFT JOIN app.wallet_entries e ON e.account_id=a.id GROUP BY a.id HAVING a.balance::numeric<>COALESCE(sum(e.delta::numeric),0) ORDER BY a.id LIMIT 100;
-- name: SchemaReady :one
SELECT count(*)=8 AND to_regclass('app.withdrawal_receiver_snapshots') IS NOT NULL AND EXISTS(SELECT 1 FROM pg_catalog.pg_proc WHERE oid=to_regprocedure('app.wallet_post(text,text[],bigint[])') AND prosecdef) AND EXISTS(SELECT 1 FROM pg_catalog.pg_proc WHERE oid=to_regprocedure('app.wallet_operation_balanced()') AND prosecdef) AND EXISTS(SELECT 1 FROM pg_catalog.pg_trigger WHERE tgrelid=to_regclass('app.wallet_operations') AND tgname='wallet_operation_conservation' AND tgenabled<>'D') AND EXISTS(SELECT 1 FROM pg_catalog.pg_trigger WHERE tgrelid=to_regclass('app.agency_host_associations') AND tgname='agency_history_integrity' AND tgenabled<>'D') FROM unnest(ARRAY['app.economy_commands','app.wallet_accounts','app.wallet_entries','app.wallet_operations','app.economy_policies','app.agency_host_associations','app.wallet_withdrawals','app.wallet_withdrawal_events']) AS names(name) WHERE to_regclass(name) IS NOT NULL;

-- name: Participant :one
SELECT EXISTS(SELECT 1 FROM app.wallet_entries e JOIN app.wallet_accounts a ON a.id=e.account_id WHERE e.operation_id=$1 AND a.owner_id=$2);

-- name: ExistingCommand :one
SELECT fingerprint,result FROM app.economy_commands WHERE actor_id=$1 AND kind=$2 AND idempotency_key=$3;
-- name: SaveCommand :exec
INSERT INTO app.economy_commands(actor_id,kind,idempotency_key,fingerprint,result) VALUES(sqlc.arg(actor_id),sqlc.arg(kind),sqlc.arg(idempotency_key),sqlc.arg(fingerprint),sqlc.arg(result)::text::jsonb);
-- name: Clock :one
SELECT clock_timestamp()::timestamptz AS now;
-- name: PackageAccountingConfigured :one
SELECT EXISTS(SELECT 1 FROM app.package_financial_policies WHERE id='00000000000000000000000000000002' AND mode='platform_full_no_vat');

-- name: ActivityEvidenceRevision :one
SELECT COALESCE((SELECT revision FROM app.live_activity_evidence_versions WHERE account_id=$1),0)::bigint AS revision;

-- name: Method :one
SELECT m.id,m.slug,m.current_version_id,v.config,v.actor_id,v.reason,v.created_at FROM app.withdrawal_methods m JOIN app.withdrawal_method_versions v ON v.id=m.current_version_id WHERE m.id=$1 FOR UPDATE OF m;
-- name: Methods :many
SELECT v.config,v.actor_id,v.reason,v.created_at FROM app.withdrawal_methods m JOIN app.withdrawal_method_versions v ON v.id=m.current_version_id WHERE (NOT sqlc.arg(enabled_only)::boolean OR v.enabled) AND (sqlc.arg(cursor)::text='' OR (v.display_order,m.id)>(SELECT old.display_order,anchor.id FROM app.withdrawal_methods anchor JOIN app.withdrawal_method_versions old ON old.id=anchor.current_version_id WHERE anchor.id=sqlc.arg(cursor))) ORDER BY v.display_order,m.id LIMIT sqlc.arg(page_limit);
-- name: CreateMethod :exec
INSERT INTO app.withdrawal_methods(id,slug) VALUES($1,$2);
-- name: InsertMethodVersion :exec
INSERT INTO app.withdrawal_method_versions(id,method_id,previous_id,config,logo_asset_id,enabled,display_order,actor_id,reason) VALUES($1,$2,NULLIF(sqlc.arg(previous_id)::text,''),sqlc.arg(config)::text::jsonb,NULLIF(sqlc.arg(logo)::text,''),$3,$4,$5,$6);
-- name: SwitchMethodVersion :exec
UPDATE app.withdrawal_methods SET current_version_id=$2 WHERE id=$1;
-- name: MethodLogo :one
SELECT id,public_url,format,width,height,frame_count,duration_ms,processing_profile FROM app.delivery_assets WHERE id=$1 AND state='ready' AND purpose='withdrawal_method_logo' AND (sqlc.arg(owner_id)::text='' OR owner_id=sqlc.arg(owner_id) AND target_id=sqlc.arg(owner_id)) AND approved_key<>'' AND public_url<>'' AND format IN('png','gif','svga') AND processing_profile IN('package-raster-v1','svga-2x-bitmap-v1') FOR SHARE;
-- name: SaveReceiver :exec
INSERT INTO app.withdrawal_receiver_snapshots(withdrawal_id,method_version_id,method_snapshot,receiver_cipher,masked_details) VALUES($1,$2,sqlc.arg(method_snapshot)::text::jsonb,$3,sqlc.arg(masked_details)::text::jsonb);
-- name: Receiver :one
SELECT method_snapshot,receiver_cipher,masked_details FROM app.withdrawal_receiver_snapshots WHERE withdrawal_id=$1;

-- name: PrivateCallPaymentGate :one
SELECT s.version_id,app.call_money_enabled() AS money_enabled FROM app.call_billing_snapshots s WHERE s.call_id=$1 AND app.private_call_visible(sqlc.arg(actor)::text,s.call_id);
