\set ON_ERROR_STOP on
-- Run only against an isolated test database after migration and fault tests.
-- Any reported row is an inconsistency. psql exits nonzero when one exists.
CREATE TEMP VIEW day5_consistency_violations AS
SELECT 'processing_claim_info' AS issue, d.id AS delivery_id
FROM deliveries d
WHERE d.status = 'PROCESSING'
  AND (d.worker_id IS NULL OR d.lease_until IS NULL OR d.claim_token IS NULL)
UNION ALL
SELECT 'nonprocessing_claim_residue', d.id
FROM deliveries d
WHERE d.status <> 'PROCESSING'
  AND (d.worker_id IS NOT NULL OR d.lease_until IS NOT NULL OR d.claim_token IS NOT NULL)
UNION ALL
SELECT 'attempt_count_mismatch', d.id
FROM deliveries d
LEFT JOIN delivery_attempts a ON a.delivery_id = d.id
GROUP BY d.id, d.attempt_count
HAVING d.attempt_count <> COUNT(a.id)
UNION ALL
SELECT 'exhausted_ready_task', d.id
FROM deliveries d
WHERE d.status IN ('PENDING', 'RETRYING') AND d.attempt_count >= d.max_attempts
UNION ALL
SELECT 'processing_attempt_mismatch', d.id
FROM deliveries d
LEFT JOIN delivery_attempts a
  ON a.delivery_id = d.id
 AND a.attempt_no = d.attempt_count
 AND a.status = 'PROCESSING'
WHERE d.status = 'PROCESSING'
GROUP BY d.id
HAVING COUNT(a.id) <> 1
UNION ALL
SELECT 'success_last_attempt_mismatch', d.id
FROM deliveries d
LEFT JOIN delivery_attempts a
  ON a.delivery_id = d.id AND a.attempt_no = d.attempt_count
WHERE d.status = 'SUCCESS' AND (a.id IS NULL OR a.status <> 'SUCCESS')
UNION ALL
SELECT 'replay_cross_application', d.id
FROM deliveries d
LEFT JOIN deliveries original ON original.id = d.replay_of_id
WHERE d.replay_of_id IS NOT NULL
  AND (original.id IS NULL OR original.application_id <> d.application_id)
UNION ALL
SELECT 'replay_duplicate_key', MIN(d.id)
FROM deliveries d
WHERE d.replay_of_id IS NOT NULL
GROUP BY d.replay_of_id, d.replay_key
HAVING COUNT(*) > 1
UNION ALL
SELECT 'replay_unique_constraint_missing', 0
WHERE NOT EXISTS (
  SELECT 1 FROM pg_constraint
  WHERE conrelid = 'deliveries'::regclass
    AND contype = 'u'
    AND conname = 'deliveries_replay_of_id_replay_key_key'
)
UNION ALL
SELECT 'attempt_sequence_mismatch', d.id
FROM deliveries d LEFT JOIN delivery_attempts a ON a.delivery_id=d.id
GROUP BY d.id HAVING COALESCE(MAX(a.attempt_no),0)<>d.attempt_count
UNION ALL
SELECT 'orphan_processing_attempt', a.delivery_id
FROM delivery_attempts a JOIN deliveries d ON d.id=a.delivery_id
WHERE a.status='PROCESSING' AND (d.status<>'PROCESSING' OR a.attempt_no<>d.attempt_count)
UNION ALL
SELECT 'recovery_requires_operator', id FROM deliveries WHERE recovery_error IS NOT NULL
UNION ALL
SELECT 'claim_constraint_missing',0 WHERE NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='deliveries'::regclass AND conname='deliveries_claim_consistency' AND convalidated)
UNION ALL
SELECT 'replay_application_fk_missing',0 WHERE NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='deliveries'::regclass AND conname='deliveries_replay_application_fk' AND convalidated)
UNION ALL
SELECT 'long_expired_lease', d.id
FROM deliveries d
WHERE d.status = 'PROCESSING'
  AND d.lease_until < clock_timestamp() - INTERVAL '5 minutes';

SELECT issue, COUNT(*) AS violations, ARRAY_AGG(delivery_id ORDER BY delivery_id) AS delivery_ids
FROM day5_consistency_violations
GROUP BY issue
ORDER BY issue;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM day5_consistency_violations) THEN
    RAISE EXCEPTION 'Day 5 consistency check failed';
  END IF;
END
$$;
