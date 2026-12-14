-- Run only after ALL old workers have stopped. Set both session settings explicitly.
-- SET eventrelay.legacy_workers_stopped = 'on';
-- SET eventrelay.legacy_cutoff = '2026-12-01T00:00:00Z';
BEGIN;
SET LOCAL lock_timeout = '3s';
SET LOCAL statement_timeout = '30s';
LOCK TABLE deliveries, delivery_attempts IN SHARE ROW EXCLUSIVE MODE;
CREATE TABLE IF NOT EXISTS legacy_processing_repair_audit (
 delivery_id bigint PRIMARY KEY,
 repaired_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 operator_name text NOT NULL DEFAULT current_user,
 source_semantics text NOT NULL,
 before_row jsonb NOT NULL,
 after_row jsonb NOT NULL
);
DO $$
DECLARE d deliveries%ROWTYPE; n integer; max_no integer; active integer; mode text; cutoff timestamptz;
BEGIN
 IF current_setting('eventrelay.legacy_workers_stopped', true) IS DISTINCT FROM 'on' THEN
  RAISE EXCEPTION 'all legacy workers must be stopped before repair';
 END IF;
 cutoff := NULLIF(current_setting('eventrelay.legacy_cutoff',true),'')::timestamptz;
 IF cutoff IS NULL OR cutoff > clock_timestamp() THEN RAISE EXCEPTION 'explicit past cutoff required'; END IF;
 FOR d IN SELECT * FROM deliveries WHERE status='PROCESSING' AND lease_until IS NULL ORDER BY id FOR UPDATE LOOP
  IF d.updated_at > cutoff THEN RAISE EXCEPTION 'delivery % newer than cutoff',d.id; END IF;
  SELECT count(*), coalesce(max(attempt_no),0), count(*) FILTER (WHERE status='PROCESSING')
   INTO n,max_no,active FROM delivery_attempts WHERE delivery_id=d.id;
  IF n <> d.attempt_count OR max_no <> d.attempt_count THEN RAISE EXCEPTION 'ambiguous attempt sequence for %',d.id; END IF;
  IF active=1 AND EXISTS(SELECT 1 FROM delivery_attempts WHERE delivery_id=d.id AND attempt_no=d.attempt_count AND status='PROCESSING') THEN
   mode := 'claim-time attempt count; existing attempt made UNKNOWN';
   UPDATE delivery_attempts SET status='UNKNOWN', finished_at=clock_timestamp(), error_message='旧版空租约修复，投递结果未知' WHERE delivery_id=d.id AND status='PROCESSING';
  ELSIF active=0 AND d.worker_id IS NULL AND d.claim_token IS NULL AND d.attempt_count < d.max_attempts THEN
   mode := 'finish-time attempt count; uncertain in-flight attempt accounted; start estimated from updated_at';
   INSERT INTO delivery_attempts(delivery_id,attempt_no,status,started_at,finished_at,error_message)
    VALUES(d.id,d.attempt_count+1,'UNKNOWN',d.updated_at,clock_timestamp(),'旧版在途投递结果未知，开始时间取旧记录更新时间');
   UPDATE deliveries SET attempt_count=attempt_count+1 WHERE id=d.id;
  ELSE
   RAISE EXCEPTION 'ambiguous legacy claim for %, manual review required',d.id;
  END IF;
  UPDATE deliveries SET status=CASE WHEN attempt_count < max_attempts THEN 'RETRYING' ELSE 'FAILED' END,
   next_attempt_at=clock_timestamp(), worker_id=NULL, claim_token=NULL, lease_until=NULL, updated_at=clock_timestamp() WHERE id=d.id;
  INSERT INTO legacy_processing_repair_audit(delivery_id,source_semantics,before_row,after_row)
   SELECT d.id,mode,to_jsonb(d),to_jsonb(x) FROM deliveries x WHERE x.id=d.id;
 END LOOP;
END $$;
COMMIT;
