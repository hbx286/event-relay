-- Apply repair_legacy_processing.sql first if legacy null leases exist.
BEGIN;
SET LOCAL lock_timeout = '3s';
SET LOCAL statement_timeout = '30s';
ALTER TABLE deliveries ADD COLUMN IF NOT EXISTS recovery_checked_at timestamptz;
ALTER TABLE deliveries ADD COLUMN IF NOT EXISTS recovery_error text;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_application_id_id_key UNIQUE(application_id,id);
ALTER TABLE deliveries DROP CONSTRAINT IF EXISTS deliveries_replay_of_id_fkey;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_replay_application_fk FOREIGN KEY(application_id,replay_of_id) REFERENCES deliveries(application_id,id);
ALTER TABLE deliveries ADD CONSTRAINT deliveries_claim_consistency CHECK (
 (status='PROCESSING' AND worker_id IS NOT NULL AND worker_id <> '' AND lease_until IS NOT NULL AND claim_token IS NOT NULL AND attempt_count>0)
 OR (status<>'PROCESSING' AND worker_id IS NULL AND lease_until IS NULL AND claim_token IS NULL)
);
COMMIT;
