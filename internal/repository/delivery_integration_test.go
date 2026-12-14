package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hbx286/event-relay/internal/model"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Run with EVENTRELAY_TEST_DSN pointing only to a disposable Day 5 database.
func integrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("EVENTRELAY_TEST_DSN")
	if dsn == "" {
		t.Skip("EVENTRELAY_TEST_DSN is unset")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "eventrelay_day5_") {
		t.Fatalf("refusing non-Day-5 database %q", name)
	}
	var exists bool
	if err := db.Raw("SELECT to_regclass('public.applications') IS NOT NULL").Scan(&exists).Error; err != nil {
		t.Fatal(err)
	}
	if !exists {
		ddl, err := os.ReadFile("../../migrations/ddl.sql")
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range strings.Split(string(ddl), ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if err := db.Exec(statement).Error; err != nil {
				t.Fatalf("apply DDL: %v", err)
			}
		}
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(30)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

func fixture(t *testing.T, db *gorm.DB, maxAttempts int32) model.Delivery {
	t.Helper()
	id := uuid.NewString()
	app := model.Application{Name: "day5-" + id, APIKeyHash: strings.ReplaceAll(id, "-", "") + strings.ReplaceAll(id, "-", ""), Enabled: true}
	if err := db.Create(&app).Error; err != nil {
		t.Fatal(err)
	}
	sub := model.Subscription{ApplicationID: app.ID, Name: "test", EventType: "day5.test", Endpoint: "http://127.0.0.1:1", Enabled: true, TimeoutMS: 1000, MaxAttempts: maxAttempts}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	event := model.Event{ApplicationID: app.ID, ExternalEventID: id, EventType: "day5.test", Payload: datatypes.JSON(`{"test":true}`)}
	if err := db.Create(&event).Error; err != nil {
		t.Fatal(err)
	}
	delivery := model.Delivery{ApplicationID: app.ID, EventID: event.ID, SubscriptionID: sub.ID, Endpoint: sub.Endpoint, TimeoutMS: 1000, MaxAttempts: maxAttempts, Status: model.DeliveryPending, NextAttemptAt: time.Now().Add(-time.Second)}
	if err := db.Create(&delivery).Error; err != nil {
		t.Fatal(err)
	}
	return delivery
}

func readDelivery(t *testing.T, db *gorm.DB, id int64) model.Delivery {
	t.Helper()
	var d model.Delivery
	if err := db.First(&d, id).Error; err != nil {
		t.Fatal(err)
	}
	return d
}

func expire(t *testing.T, db *gorm.DB, id int64) {
	t.Helper()
	if err := db.Exec("UPDATE deliveries SET lease_until = clock_timestamp() - interval '1 second' WHERE id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
}

func TestRepositoryIntegration(t *testing.T) {
	db := integrationDB(t)
	repo := NewDeliveryRepository(db)
	ctx := context.Background()

	t.Run("concurrent claim and atomic attempt creation", func(t *testing.T) {
		d := fixture(t, db, 3)
		const n = 16
		var wg sync.WaitGroup
		results := make(chan *model.Delivery, n)
		errs := make(chan error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				got, err := repo.Claim(ctx, d.ID, fmt.Sprintf("w%d", i), time.Second)
				results <- got
				errs <- err
			}(i)
		}
		wg.Wait()
		close(results)
		close(errs)
		claimed := 0
		for got := range results {
			if got != nil {
				claimed++
			}
		}
		for err := range errs {
			if err != nil {
				t.Errorf("Claim: %v", err)
			}
		}
		var count int64
		if err := db.Model(&model.DeliveryAttempt{}).Where("delivery_id = ?", d.ID).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if claimed != 1 || count != 1 || readDelivery(t, db, d.ID).AttemptCount != 1 {
			t.Fatalf("claimed=%d attempts=%d", claimed, count)
		}
		fresh := readDelivery(t, db, d.ID)
		if err := repo.Finish(ctx, *fresh.ClaimToken, model.DeliverySuccess, nil, &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptSuccess}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("claim rolls back when attempt insert fails", func(t *testing.T) {
		d := fixture(t, db, 3)
		// A preexisting (delivery_id, attempt_no) conflicts with Claim's insert.
		bad := model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptUnknown}
		if err := db.Create(&bad).Error; err != nil {
			t.Fatal(err)
		}
		if got, err := repo.Claim(ctx, d.ID, "w", time.Second); err == nil || got != nil {
			t.Fatalf("Claim result=%v error=%v", got, err)
		}
		fresh := readDelivery(t, db, d.ID)
		if fresh.Status != model.DeliveryPending || fresh.AttemptCount != 0 || fresh.ClaimToken != nil {
			t.Fatalf("partial claim persisted: %+v", fresh)
		}
		if err := db.Delete(&bad).Error; err != nil {
			t.Fatal(err)
		}
	})

	t.Run("finish rolls back when attempt update fails", func(t *testing.T) {
		d := fixture(t, db, 3)
		claim, err := repo.Claim(ctx, d.ID, "w", time.Second)
		if err != nil || claim == nil {
			t.Fatalf("claim=%v err=%v", claim, err)
		}
		// Make the conditional Attempt update affect no row.
		if err := db.Exec("UPDATE delivery_attempts SET status = 'UNKNOWN' WHERE delivery_id = ?", d.ID).Error; err != nil {
			t.Fatal(err)
		}
		attempt := &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptSuccess}
		if err := repo.Finish(ctx, *claim.ClaimToken, model.DeliverySuccess, nil, attempt); err == nil {
			t.Fatal("Finish succeeded despite missing PROCESSING attempt")
		}
		fresh := readDelivery(t, db, d.ID)
		if fresh.Status != model.DeliveryProcessing || fresh.ClaimToken == nil {
			t.Fatalf("partial Finish persisted: %+v", fresh)
		}
		if err := db.Exec("UPDATE delivery_attempts SET status = 'PROCESSING' WHERE delivery_id = ?", d.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := repo.Finish(ctx, *claim.ClaimToken, model.DeliverySuccess, nil, attempt); err != nil {
			t.Fatal(err)
		}
		var saved model.DeliveryAttempt
		if err := db.Where("delivery_id = ?", d.ID).First(&saved).Error; err != nil {
			t.Fatal(err)
		}
		if readDelivery(t, db, d.ID).Status != model.DeliverySuccess || saved.Status != model.AttemptSuccess {
			t.Fatalf("non-atomic finish: %s", saved.Status)
		}
	})

	t.Run("finish rolls back on attempt SQL constraint error", func(t *testing.T) {
		d := fixture(t, db, 3)
		claim, err := repo.Claim(ctx, d.ID, "w", time.Second)
		if err != nil || claim == nil {
			t.Fatalf("claim=%v err=%v", claim, err)
		}
		invalid := &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptStatus("BOGUS")}
		if err := repo.Finish(ctx, *claim.ClaimToken, model.DeliverySuccess, nil, invalid); err == nil {
			t.Fatal("Finish ignored attempt status CHECK failure")
		}
		fresh := readDelivery(t, db, d.ID)
		var attempt model.DeliveryAttempt
		if err := db.Where("delivery_id = ?", d.ID).First(&attempt).Error; err != nil {
			t.Fatal(err)
		}
		if fresh.Status != model.DeliveryProcessing || attempt.Status != model.AttemptProcessing {
			t.Fatalf("partial Finish after SQL error: delivery=%s attempt=%s", fresh.Status, attempt.Status)
		}
		valid := &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptSuccess}
		if err := repo.Finish(ctx, *claim.ClaimToken, model.DeliverySuccess, nil, valid); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("expired lease unknown and stale token", func(t *testing.T) {
		d := fixture(t, db, 3)
		first, err := repo.Claim(ctx, d.ID, "first", time.Second)
		if err != nil || first == nil {
			t.Fatalf("claim=%v err=%v", first, err)
		}
		expire(t, db, d.ID)
		count, err := repo.RecoverExpired(ctx, 10, func(int32) time.Duration { return 0 })
		if err != nil || count < 1 {
			t.Fatalf("recover=%d err=%v", count, err)
		}
		var old model.DeliveryAttempt
		if err := db.Where("delivery_id = ? AND attempt_no = 1", d.ID).First(&old).Error; err != nil {
			t.Fatal(err)
		}
		if old.Status != model.AttemptUnknown || old.FinishedAt == nil {
			t.Fatalf("old attempt=%+v", old)
		}
		second, err := repo.Claim(ctx, d.ID, "second", time.Second)
		if err != nil || second == nil {
			t.Fatalf("second claim=%v err=%v", second, err)
		}
		stale := &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptSuccess}
		if err := repo.Finish(ctx, *first.ClaimToken, model.DeliverySuccess, nil, stale); err == nil {
			t.Fatal("stale token overwrote new claim")
		}
		if fresh := readDelivery(t, db, d.ID); fresh.Status != model.DeliveryProcessing || fresh.AttemptCount != 2 {
			t.Fatalf("new claim changed: %+v", fresh)
		}
		if err := repo.Finish(ctx, *second.ClaimToken, model.DeliveryFailed, nil, &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 2, Status: model.AttemptFailed}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("exhausted lease fails", func(t *testing.T) {
		d := fixture(t, db, 1)
		if _, err := repo.Claim(ctx, d.ID, "w", time.Second); err != nil {
			t.Fatal(err)
		}
		expire(t, db, d.ID)
		if _, err := repo.RecoverExpired(ctx, 10, func(int32) time.Duration { return 0 }); err != nil {
			t.Fatal(err)
		}
		if got := readDelivery(t, db, d.ID); got.Status != model.DeliveryFailed || got.ClaimToken != nil {
			t.Fatalf("expired exhausted=%+v", got)
		}
	})

	t.Run("concurrent recovery only once", func(t *testing.T) {
		d := fixture(t, db, 3)
		if _, err := repo.Claim(ctx, d.ID, "w", time.Second); err != nil {
			t.Fatal(err)
		}
		expire(t, db, d.ID)
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := repo.RecoverExpired(ctx, 10, func(int32) time.Duration { return 0 })
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Errorf("recover: %v", err)
			}
		}
		var count int64
		if err := db.Model(&model.DeliveryAttempt{}).Where("delivery_id = ? AND status = 'UNKNOWN'", d.ID).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("UNKNOWN attempts=%d", count)
		}
	})

	t.Run("concurrent replay keys and application isolation", func(t *testing.T) {
		original := fixture(t, db, 1)
		other := fixture(t, db, 1)
		if err := db.Model(&model.Delivery{}).Where("id IN ?", []int64{original.ID, other.ID}).Update("status", model.DeliveryFailed).Error; err != nil {
			t.Fatal(err)
		}
		const n = 12
		var wg sync.WaitGroup
		ids := make(chan int64, n)
		created := make(chan bool, n)
		errs := make(chan error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				key := "same-key"
				replay := &model.Delivery{ApplicationID: original.ApplicationID, EventID: original.EventID, SubscriptionID: original.SubscriptionID, Endpoint: original.Endpoint, TimeoutMS: original.TimeoutMS, MaxAttempts: original.MaxAttempts, Status: model.DeliveryPending, NextAttemptAt: time.Now(), ReplayOfID: &original.ID, ReplayKey: &key}
				wasCreated, err := repo.CreateReplay(ctx, replay)
				if err == nil && !wasCreated {
					existing, lookupErr := repo.GetByReplayKey(ctx, original.ApplicationID, original.ID, key)
					if lookupErr == nil {
						replay = existing
					}
					err = lookupErr
				}
				ids <- replay.ID
				created <- wasCreated
				errs <- err
			}()
		}
		wg.Wait()
		close(ids)
		close(created)
		close(errs)
		var firstID int64
		for id := range ids {
			if firstID == 0 {
				firstID = id
			}
			if id != firstID {
				t.Errorf("different replay IDs: %d and %d", firstID, id)
			}
		}
		createdCount := 0
		for didCreate := range created {
			if didCreate {
				createdCount++
			}
		}
		for err := range errs {
			if err != nil {
				t.Errorf("replay: %v", err)
			}
		}
		if createdCount != 1 || firstID == 0 {
			t.Fatalf("created=%d id=%d", createdCount, firstID)
		}
		key := "different-key"
		another := &model.Delivery{ApplicationID: original.ApplicationID, EventID: original.EventID, SubscriptionID: original.SubscriptionID, Endpoint: original.Endpoint, TimeoutMS: original.TimeoutMS, MaxAttempts: original.MaxAttempts, Status: model.DeliveryPending, NextAttemptAt: time.Now(), ReplayOfID: &original.ID, ReplayKey: &key}
		if created, err := repo.CreateReplay(ctx, another); err != nil || !created || another.ID == firstID {
			t.Fatalf("different key created=%v id=%d err=%v", created, another.ID, err)
		}
		if _, err := repo.GetByID(ctx, other.ApplicationID, firstID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("cross-app GetByID: %v", err)
		}
		if _, err := repo.GetByReplayKey(ctx, other.ApplicationID, original.ID, "same-key"); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("cross-app GetByReplayKey: %v", err)
		}
		// Replay rows are terminalized so a later worker test cannot consume them.
		if err := db.Model(&model.Delivery{}).Where("id IN ?", []int64{firstID, another.ID}).Update("status", model.DeliveryFailed).Error; err != nil {
			t.Fatal(err)
		}
	})

	t.Run("database cross-application replay behavior", func(t *testing.T) {
		original := fixture(t, db, 1)
		other := fixture(t, db, 1)
		key := "cross-application"
		replay := &model.Delivery{ApplicationID: other.ApplicationID, EventID: other.EventID, SubscriptionID: other.SubscriptionID, Endpoint: other.Endpoint, TimeoutMS: other.TimeoutMS, MaxAttempts: other.MaxAttempts, Status: model.DeliveryPending, NextAttemptAt: time.Now(), ReplayOfID: &original.ID, ReplayKey: &key}
		created, err := repo.CreateReplay(ctx, replay)
		if err == nil || created {
			t.Fatal("database accepted cross-application replay")
		}

	})

	t.Run("legacy missing lease remains stuck", func(t *testing.T) {
		d := fixture(t, db, 3)
		if _, err := repo.Claim(ctx, d.ID, "w", time.Second); err != nil {
			t.Fatal(err)
		}
		// Simulate a pre-migration database, then run the explicit audited repair.
		if err := db.Exec("ALTER TABLE deliveries DROP CONSTRAINT deliveries_claim_consistency").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("UPDATE deliveries SET lease_until=NULL WHERE id=?", d.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("SET eventrelay.legacy_workers_stopped='on'").Error; err != nil {
			t.Fatal(err)
		}
		// Run settings and repair on one pinned connection through a transaction.
		repair, err := os.ReadFile("../../migrations/repair_legacy_processing.sql")
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, _ := db.DB()
		conn, err := sqlDB.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if _, err = conn.ExecContext(ctx, "SET eventrelay.legacy_workers_stopped='on'; SET eventrelay.legacy_cutoff='2099-01-01'"); err != nil {
			t.Fatal(err)
		}
		// Explicit cutoff is a past PostgreSQL time, after the fixture was last updated.
		if _, err = conn.ExecContext(ctx, "SELECT set_config('eventrelay.legacy_cutoff',clock_timestamp()::text,false)"); err != nil {
			t.Fatal(err)
		}
		if _, err = conn.ExecContext(ctx, string(repair)); err != nil {
			t.Fatal(err)
		}
		if got := readDelivery(t, db, d.ID); got.Status != model.DeliveryRetrying || got.AttemptCount != 1 {
			t.Fatalf("legacy processing not repaired: %+v", got)
		}
		var a model.DeliveryAttempt
		db.Where("delivery_id=?", d.ID).First(&a)
		if a.Status != model.AttemptUnknown {
			t.Fatal("legacy outcome not UNKNOWN")
		}
		var audits int64
		db.Table("legacy_processing_repair_audit").Where("delivery_id=?", d.ID).Count(&audits)
		if audits != 1 {
			t.Fatal("missing audit")
		}
		if err := db.Exec(`ALTER TABLE deliveries ADD CONSTRAINT deliveries_claim_consistency CHECK ((status='PROCESSING' AND worker_id IS NOT NULL AND worker_id<>'' AND lease_until IS NOT NULL AND claim_token IS NOT NULL AND attempt_count>0) OR (status<>'PROCESSING' AND worker_id IS NULL AND lease_until IS NULL AND claim_token IS NULL))`).Error; err != nil {
			t.Fatal(err)
		}

	})

	t.Run("bad attempt does not block healthy recovery", func(t *testing.T) {
		bad := fixture(t, db, 3)
		good := fixture(t, db, 3)
		for _, d := range []model.Delivery{bad, good} {
			if _, err := repo.Claim(ctx, d.ID, "w", time.Second); err != nil {
				t.Fatal(err)
			}
			expire(t, db, d.ID)
		}
		if err := db.Exec("DELETE FROM delivery_attempts WHERE delivery_id = ?", bad.ID).Error; err != nil {
			t.Fatal(err)
		}
		_, _ = repo.RecoverExpired(ctx, 10, func(int32) time.Duration { return 0 })
		if got := readDelivery(t, db, good.ID); got.Status != model.DeliveryRetrying {
			t.Errorf("healthy task blocked by bad attempt: status=%s", got.Status)
		}
		// Restore both fixtures after observing the failure.
		for _, d := range []model.Delivery{bad, good} {
			if err := db.Exec("UPDATE deliveries SET status='FAILED', worker_id=NULL, lease_until=NULL, claim_token=NULL, recovery_error=NULL,recovery_checked_at=NULL WHERE id=?", d.ID).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Exec("INSERT INTO delivery_attempts(delivery_id,attempt_no,status,finished_at) VALUES (?,1,'UNKNOWN',clock_timestamp())", bad.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("UPDATE delivery_attempts SET status='UNKNOWN', finished_at=clock_timestamp() WHERE delivery_id=?", good.ID).Error; err != nil {
			t.Fatal(err)
		}
	})
}

func TestRecoveryBatchFairnessAndSQLIsolation(t *testing.T) {
	db := integrationDB(t)
	repo := NewDeliveryRepository(db)
	ctx := context.Background()
	var bad []model.Delivery
	for i := 0; i < 4; i++ {
		d := fixture(t, db, 2)
		if _, err := repo.Claim(ctx, d.ID, "bad", time.Second); err != nil {
			t.Fatal(err)
		}
		expire(t, db, d.ID)
		bad = append(bad, d)
	}
	good := fixture(t, db, 2)
	repo.Claim(ctx, good.ID, "good", time.Second)
	expire(t, db, good.ID)
	// A real PostgreSQL constraint error must be rolled back to a per-task savepoint.
	sql := fmt.Sprintf(`CREATE FUNCTION day5_reject_recovery() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF OLD.delivery_id=%d AND NEW.status='UNKNOWN' THEN RAISE EXCEPTION 'injected recovery SQL error'; END IF; RETURN NEW; END $$; CREATE TRIGGER day5_reject_recovery BEFORE UPDATE ON delivery_attempts FOR EACH ROW EXECUTE FUNCTION day5_reject_recovery()`, bad[0].ID)
	if err := db.Exec(sql).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP TRIGGER IF EXISTS day5_reject_recovery ON delivery_attempts; DROP FUNCTION IF EXISTS day5_reject_recovery()")
	for _, d := range bad[1:] {
		if err := db.Exec("DELETE FROM delivery_attempts WHERE delivery_id=?", d.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		_, _ = repo.RecoverExpired(ctx, 1, func(int32) time.Duration { return 0 })
	}
	if got := readDelivery(t, db, good.ID); got.Status != model.DeliveryRetrying {
		t.Fatalf("bad rows starved good task: %s", got.Status)
	}
	for i, d := range bad {
		got := readDelivery(t, db, d.ID)
		if got.Status != model.DeliveryProcessing {
			t.Fatal("bad row silently terminalized")
		}
		var diagnostic string
		db.Raw("SELECT recovery_error FROM deliveries WHERE id=?", d.ID).Scan(&diagnostic)
		if diagnostic == "" {
			t.Fatal("missing recovery diagnostic")
		}
		// Repair only the intentionally corrupted test fixtures.
		if err := db.Exec("UPDATE deliveries SET status='FAILED',worker_id=NULL,lease_until=NULL,claim_token=NULL,recovery_error=NULL,recovery_checked_at=NULL WHERE id=?", d.ID).Error; err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			db.Exec("DROP TRIGGER day5_reject_recovery ON delivery_attempts; DROP FUNCTION day5_reject_recovery()")
			db.Exec("UPDATE delivery_attempts SET status='UNKNOWN',finished_at=clock_timestamp() WHERE delivery_id=?", d.ID)
		} else {
			db.Exec("INSERT INTO delivery_attempts(delivery_id,attempt_no,status,finished_at) VALUES (?,1,'UNKNOWN',clock_timestamp())", d.ID)
		}
	}
}

func TestRepositoryDeadlineAndDatabaseClock(t *testing.T) {
	db := integrationDB(t)
	repo := NewDeliveryRepository(db)
	ctx := context.Background()
	d := fixture(t, db, 3)
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if err := tx.Exec("LOCK TABLE deliveries IN ACCESS EXCLUSIVE MODE").Error; err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err := repo.ListReady(ctx, 1)
	elapsed := time.Since(start)
	tx.Rollback()
	if err == nil || elapsed > 4*time.Second {
		t.Fatalf("ListReady unbounded: %s %v", elapsed, err)
	}
	claimed, err := repo.Claim(ctx, d.ID, "clock", time.Second)
	if err != nil || claimed == nil {
		t.Fatalf("claim %v", err)
	}
	delay := 2 * time.Second
	if err := repo.Finish(ctx, *claimed.ClaimToken, model.DeliveryRetrying, &delay, &model.DeliveryAttempt{DeliveryID: d.ID, AttemptNo: 1, Status: model.AttemptFailed}); err != nil {
		t.Fatal(err)
	}
	var seconds float64
	if err := db.Raw("SELECT EXTRACT(EPOCH FROM next_attempt_at-clock_timestamp()) FROM deliveries WHERE id=?", d.ID).Scan(&seconds).Error; err != nil {
		t.Fatal(err)
	}
	if seconds < 1 || seconds > 2.1 {
		t.Fatalf("retry not relative to database clock: %f", seconds)
	}
	if ready, err := repo.ListReady(ctx, 10000); err != nil {
		t.Fatal(err)
	} else {
		for _, r := range ready {
			if r.ID == d.ID {
				t.Fatal("future retry scheduled early")
			}
		}
	}
}

func TestRecoveryAttemptLockDoesNotRollbackHealthyTask(t *testing.T) {
	db := integrationDB(t)
	repo := NewDeliveryRepository(db)
	ctx := context.Background()
	bad := fixture(t, db, 2)
	good := fixture(t, db, 2)
	for _, d := range []model.Delivery{bad, good} {
		if _, err := repo.Claim(ctx, d.ID, "lock", time.Second); err != nil {
			t.Fatal(err)
		}
		expire(t, db, d.ID)
	}
	tx := db.Begin()
	defer tx.Rollback()
	if err := tx.Exec("SELECT id FROM delivery_attempts WHERE delivery_id=? FOR UPDATE", bad.ID).Error; err != nil {
		t.Fatal(err)
	}
	count, err := repo.RecoverExpired(ctx, 10000, func(int32) time.Duration { return 0 })
	if err == nil || count < 1 {
		t.Fatalf("expected partial recovery and explicit error: %d %v", count, err)
	}
	if got := readDelivery(t, db, good.ID); got.Status != model.DeliveryRetrying {
		t.Fatal("healthy task rolled back behind attempt lock")
	}
	tx.Rollback()
	if _, err = repo.RecoverExpired(ctx, 10000, func(int32) time.Duration { return 0 }); err != nil {
		t.Fatal(err)
	}
	if got := readDelivery(t, db, bad.ID); got.Status != model.DeliveryRetrying {
		t.Fatal("unlocked task not recovered")
	}
}

func TestLegacyFinishTimeCountMigration(t *testing.T) {
	db := integrationDB(t)
	ctx := context.Background()
	sqlDB, _ := db.DB()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	repair, err := os.ReadFile("../../migrations/repair_legacy_processing.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.ExecContext(ctx, "ALTER TABLE deliveries DROP CONSTRAINT deliveries_claim_consistency"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`ALTER TABLE deliveries ADD CONSTRAINT deliveries_claim_consistency CHECK ((status='PROCESSING' AND worker_id IS NOT NULL AND worker_id<>'' AND lease_until IS NOT NULL AND claim_token IS NOT NULL AND attempt_count>0) OR (status<>'PROCESSING' AND worker_id IS NULL AND lease_until IS NULL AND claim_token IS NULL))`)
	first := fixture(t, db, 2)
	last := fixture(t, db, 2)
	if err = db.Exec("UPDATE deliveries SET status='PROCESSING' WHERE id IN ?", []int64{first.ID, last.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO delivery_attempts(delivery_id,attempt_no,status,finished_at) VALUES (?,1,'FAILED',clock_timestamp());", last.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("UPDATE deliveries SET attempt_count=1 WHERE id=?", last.ID).Error; err != nil {
		t.Fatal(err)
	}
	conn.ExecContext(ctx, "SET eventrelay.legacy_workers_stopped='off'")
	if _, err = conn.ExecContext(ctx, string(repair)); err == nil {
		t.Fatal("repair accepted running legacy workers")
	}
	conn.ExecContext(ctx, "ROLLBACK")
	conn.ExecContext(ctx, "SET eventrelay.legacy_workers_stopped='on'; SELECT set_config('eventrelay.legacy_cutoff',clock_timestamp()::text,false)")
	if _, err = conn.ExecContext(ctx, string(repair)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id     int64
		count  int32
		status model.DeliveryStatus
	}{{first.ID, 1, model.DeliveryRetrying}, {last.ID, 2, model.DeliveryFailed}} {
		got := readDelivery(t, db, tc.id)
		if got.AttemptCount != tc.count || got.Status != tc.status {
			t.Fatalf("legacy count migration: %+v", got)
		}
		var a model.DeliveryAttempt
		if err := db.Where("delivery_id=? AND attempt_no=?", tc.id, tc.count).First(&a).Error; err != nil {
			t.Fatal(err)
		}
		if a.Status != model.AttemptUnknown {
			t.Fatal("unknown outcome lost")
		}
	}
	if _, err = conn.ExecContext(ctx, string(repair)); err != nil {
		t.Fatalf("repair rerun: %v", err)
	}
	var count int64
	db.Table("legacy_processing_repair_audit").Where("delivery_id IN ?", []int64{first.ID, last.ID}).Count(&count)
	if count != 2 {
		t.Fatal("repair audit not idempotent")
	}
}

func TestRecoverySkipsLockedDeliveryBeforeBatchLimit(t *testing.T) {
	db := integrationDB(t)
	repo := NewDeliveryRepository(db)
	ctx := context.Background()
	bad := fixture(t, db, 2)
	good := fixture(t, db, 2)
	for _, d := range []model.Delivery{bad, good} {
		if _, err := repo.Claim(ctx, d.ID, "locked-delivery", time.Second); err != nil {
			t.Fatal(err)
		}
		expire(t, db, d.ID)
	}
	tx := db.Begin()
	defer tx.Rollback()
	if err := tx.Exec("SELECT id FROM deliveries WHERE id=? FOR UPDATE", bad.ID).Error; err != nil {
		t.Fatal(err)
	}
	count, err := repo.RecoverExpired(ctx, 1, func(int32) time.Duration { return 0 })
	if err != nil || count != 1 {
		t.Fatalf("recovery behind locked delivery: %d %v", count, err)
	}
	if got := readDelivery(t, db, good.ID); got.Status != model.DeliveryRetrying {
		t.Fatal("locked delivery starved healthy task")
	}
	tx.Rollback()
	if _, err = repo.RecoverExpired(ctx, 10000, func(int32) time.Duration { return 0 }); err != nil {
		t.Fatal(err)
	}
}
