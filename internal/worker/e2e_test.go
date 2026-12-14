package worker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hbx286/event-relay/internal/config"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/router"
	"github.com/hbx286/event-relay/internal/webhook"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func e2eDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("EVENTRELAY_E2E_DSN")
	if dsn == "" {
		t.Skip("EVENTRELAY_E2E_DSN is unset")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "eventrelay_day5_e2e_") {
		t.Fatalf("refusing non-Day-5 database %q", name)
	}
	var exists bool
	if err := db.Raw("SELECT to_regclass('public.delivery_attempts') IS NOT NULL").Scan(&exists).Error; err != nil {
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
	sqlDB.SetMaxOpenConns(20)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

func e2eApp(t *testing.T, db *gorm.DB) (model.Application, string) {
	t.Helper()
	key := uuid.NewString()
	hash := sha256.Sum256([]byte(key))
	app := model.Application{Name: "day5-e2e-" + key, APIKeyHash: hex.EncodeToString(hash[:]), Enabled: true}
	if err := db.Create(&app).Error; err != nil {
		t.Fatal(err)
	}
	return app, key
}

func e2eDelivery(t *testing.T, db *gorm.DB, app model.Application, endpoint string, maxAttempts int32, timeoutMS int32) model.Delivery {
	t.Helper()
	id := uuid.NewString()
	sub := model.Subscription{ApplicationID: app.ID, Name: id, EventType: "e2e.test", Endpoint: endpoint, Enabled: true, TimeoutMS: timeoutMS, MaxAttempts: maxAttempts}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	event := model.Event{ApplicationID: app.ID, ExternalEventID: id, EventType: "e2e.test", Payload: datatypes.JSON(`{"id":1}`)}
	if err := db.Create(&event).Error; err != nil {
		t.Fatal(err)
	}
	d := model.Delivery{ApplicationID: app.ID, EventID: event.ID, SubscriptionID: sub.ID, Endpoint: endpoint, TimeoutMS: timeoutMS, MaxAttempts: maxAttempts, Status: model.DeliveryPending, NextAttemptAt: time.Now().Add(-time.Second)}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	return d
}

func pollDelivery(t *testing.T, db *gorm.DB, id int64, want model.DeliveryStatus) model.Delivery {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var d model.Delivery
		if err := db.First(&d, id).Error; err != nil {
			t.Fatal(err)
		}
		if d.Status == want {
			return d
		}
		if (d.Status == model.DeliverySuccess || d.Status == model.DeliveryFailed) && d.Status != want {
			t.Errorf("delivery %d reached %s, want %s (attempts=%d)", id, d.Status, want, d.AttemptCount)
			return d
		}
		time.Sleep(10 * time.Millisecond)
	}
	var d model.Delivery
	_ = db.First(&d, id).Error
	t.Fatalf("delivery %d did not reach %s; got %s (attempts=%d)", id, want, d.Status, d.AttemptCount)
	return d
}

type apiResponse struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}

func requestAPI(t *testing.T, client *http.Client, method, url, key, replayKey string, wantHTTP, wantCode int) apiResponse {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	if replayKey != "" {
		req.Header.Set("Idempotency-Key", replayKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != wantHTTP || body.Code != wantCode {
		t.Errorf("%s: HTTP=%d code=%d, want HTTP=%d code=%d", url, resp.StatusCode, body.Code, wantHTTP, wantCode)
	}
	return body
}

func TestDeliveryWorkerEndToEnd(t *testing.T) {
	db := e2eDB(t)
	app, key := e2eApp(t, db)
	other, otherKey := e2eApp(t, db)
	var mu sync.Mutex
	calls := map[string]int{}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path]++
		n := calls[r.URL.Path]
		mu.Unlock()
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(200)
		case "/bad":
			w.WriteHeader(400)
		case "/rate":
			w.WriteHeader(429)
		case "/unavailable":
			w.WriteHeader(503)
		case "/flaky":
			if n < 3 {
				w.WriteHeader(503)
			} else {
				w.WriteHeader(200)
			}
		case "/timeout", "/shutdown":
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
		case "/large":
			w.WriteHeader(200)
			_, _ = io.WriteString(w, strings.Repeat("x", webhook.MaxResponseBodySize+1))
		case "/disconnect":
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				conn.Close()
			}
		}
	}))
	defer func() { receiver.CloseClientConnections(); receiver.Close() }()
	api := httptest.NewServer(router.New(db))
	defer api.Close()
	paths := []string{"/ok", "/bad", "/rate", "/unavailable", "/flaky", "/timeout", "/large", "/disconnect", "/shutdown"}
	endpoints := make([]string, len(paths))
	for i, path := range paths {
		endpoints[i] = receiver.URL + path
	}
	cfg := config.WorkerConfig{Count: 2, ChannelCapacity: 8, BatchSize: 16, PollInterval: 10 * time.Millisecond, ShutdownTimeout: 50 * time.Millisecond, ForceShutdownTimeout: time.Second, RetryBaseDelay: 10 * time.Millisecond, RetryMaxDelay: 20 * time.Millisecond, LeaseBuffer: 100 * time.Millisecond, RecoveryBatchSize: 20}
	httpCfg := config.HTTPConfig{MaxIdleConns: 8, MaxIdleConnsPerHost: 8, MaxConnsPerHost: 8, DialTimeout: time.Second}
	newWorker := func() (*DeliveryWorker, *webhook.WebhookClient) {
		client := webhook.NewWebhookClient(endpoints, httpCfg)
		return NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, cfg), client
	}

	// Preclaim a task as if its previous worker died, then expire its lease.
	crashed := e2eDelivery(t, db, app, receiver.URL+"/ok", 3, 100)
	claim, err := repository.NewDeliveryRepository(db).Claim(context.Background(), crashed.ID, "dead-worker", time.Second)
	if err != nil || claim == nil {
		t.Fatalf("preclaim=%v err=%v", claim, err)
	}
	if err := db.Exec("UPDATE deliveries SET lease_until=clock_timestamp()-interval '1 second' WHERE id=?", crashed.ID).Error; err != nil {
		t.Fatal(err)
	}
	w1, c1 := newWorker()
	w2, c2 := newWorker()
	defer c1.Close()
	defer c2.Close()
	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); w1.Run(ctx1) }()
	go func() { defer wg.Done(); w2.Run(ctx2) }()
	defer func() { cancel1(); cancel2(); wg.Wait() }()
	if got := pollDelivery(t, db, crashed.ID, model.DeliverySuccess); got.AttemptCount != 2 {
		t.Errorf("recovered task attempts=%d, want 2", got.AttemptCount)
	}

	for _, tc := range []struct {
		path     string
		want     model.DeliveryStatus
		attempts int32
	}{
		{"/ok", model.DeliverySuccess, 1}, {"/bad", model.DeliveryFailed, 1},
		{"/rate", model.DeliveryFailed, 2}, {"/unavailable", model.DeliveryFailed, 2},
		{"/flaky", model.DeliverySuccess, 3}, {"/timeout", model.DeliveryFailed, 2},
		{"/large", model.DeliverySuccess, 1}, {"/disconnect", model.DeliveryFailed, 2},
	} {
		t.Run(tc.path, func(t *testing.T) {
			d := e2eDelivery(t, db, app, receiver.URL+tc.path, 2, 30)
			if tc.path == "/flaky" {
				d.MaxAttempts = 3
				if err := db.Model(&d).Update("max_attempts", 3).Error; err != nil {
					t.Fatal(err)
				}
			}
			got := pollDelivery(t, db, d.ID, tc.want)
			if got.AttemptCount != tc.attempts {
				t.Errorf("attempt_count=%d, want %d", got.AttemptCount, tc.attempts)
			}
			if tc.path == "/large" {
				t.Log("WebhookClient reports an oversized response error; Worker persists SUCCESS after HTTP 200")
			}
		})
	}

	// A normal task must keep making progress while several failures retry.
	var retryingTasks []model.Delivery
	for i := 0; i < 6; i++ {
		retryingTasks = append(retryingTasks, e2eDelivery(t, db, app, receiver.URL+"/unavailable", 2, 30))
	}
	normal := e2eDelivery(t, db, app, receiver.URL+"/ok", 1, 30)
	pollDelivery(t, db, normal.ID, model.DeliverySuccess)
	for _, task := range retryingTasks {
		pollDelivery(t, db, task.ID, model.DeliveryFailed)
	}

	// Replay API assertions cover both HTTP status and JSON business code.
	failed := e2eDelivery(t, db, app, receiver.URL+"/bad", 1, 30)
	pollDelivery(t, db, failed.ID, model.DeliveryFailed)
	detailURL := fmt.Sprintf("%s/api/v1/deliveries/%d", api.URL, failed.ID)
	detail := requestAPI(t, api.Client(), http.MethodGet, detailURL, key, "", 200, 0)
	var detailData struct {
		First *time.Time `json:"first_attempt_at"`
		Last  *time.Time `json:"last_attempt_at"`
	}
	if err := json.Unmarshal(detail.Data, &detailData); err != nil {
		t.Fatal(err)
	}
	if detailData.First == nil || detailData.Last == nil {
		t.Fatal("delivery detail omitted attempt times")
	}
	listURL := fmt.Sprintf("%s/api/v1/events/%d/deliveries", api.URL, failed.EventID)
	list := requestAPI(t, api.Client(), http.MethodGet, listURL, key, "", 200, 0)
	var listData struct {
		List []struct {
			First *time.Time `json:"first_attempt_at"`
			Last  *time.Time `json:"last_attempt_at"`
		} `json:"list"`
	}
	if err := json.Unmarshal(list.Data, &listData); err != nil {
		t.Fatal(err)
	}
	if len(listData.List) == 0 {
		t.Fatal("event delivery list is empty")
	}
	if listData.List[0].First == nil || listData.List[0].Last == nil {
		t.Fatal("list omitted attempt times present in detail")
	}

	if !listData.List[0].First.Equal(*detailData.First) || !listData.List[0].Last.Equal(*detailData.Last) {
		t.Fatal("list attempt times differ from detail")
	}
	url := fmt.Sprintf("%s/api/v1/deliveries/%d/replay", api.URL, failed.ID)
	requestAPI(t, api.Client(), http.MethodPost, url, "", "same", 401, 40100)
	requestAPI(t, api.Client(), http.MethodPost, url, key, "", 400, 40000)
	requestAPI(t, api.Client(), http.MethodPost, url, otherKey, "same", 200, 10001)
	requestAPI(t, api.Client(), http.MethodGet, fmt.Sprintf("%s/api/v1/deliveries/%d", api.URL, failed.ID), otherKey, "", 200, 10001)
	const replayN = 10
	var replayWG sync.WaitGroup
	type replayResult struct {
		key     string
		id      int64
		created bool
	}
	results := make(chan replayResult, replayN)
	for i := 0; i < replayN; i++ {
		replayWG.Add(1)
		go func(i int) {
			defer replayWG.Done()
			replayKey := "same"
			if i%2 == 1 {
				replayKey = "different"
			}
			body := requestAPI(t, api.Client(), http.MethodPost, url, key, replayKey, 200, 0)
			var item struct {
				ID      int64 `json:"id"`
				Created bool  `json:"created"`
			}
			if err := json.Unmarshal(body.Data, &item); err != nil {
				t.Error(err)
			}
			results <- replayResult{key: replayKey, id: item.ID, created: item.Created}
		}(i)
	}
	replayWG.Wait()
	close(results)
	ids := map[string]int64{}
	createdCount := map[string]int{}
	for result := range results {
		if ids[result.key] == 0 {
			ids[result.key] = result.id
		}
		if result.id != ids[result.key] {
			t.Errorf("key %s yielded IDs %d and %d", result.key, ids[result.key], result.id)
		}
		if result.created {
			createdCount[result.key]++
		}
	}
	for _, replayKey := range []string{"same", "different"} {
		if ids[replayKey] == 0 || createdCount[replayKey] != 1 {
			t.Errorf("key %s id=%d created=%d", replayKey, ids[replayKey], createdCount[replayKey])
		}
	}
	if ids["same"] == ids["different"] {
		t.Error("different replay key reused delivery")
	}
	pollDelivery(t, db, ids["same"], model.DeliveryFailed)
	pollDelivery(t, db, ids["different"], model.DeliveryFailed)
	_ = other // second application is used through its API key above.

	// Stop workers while a request is in flight. The attempt should be UNKNOWN.
	shutdown := e2eDelivery(t, db, app, receiver.URL+"/shutdown", 2, 1000)
	pollDelivery(t, db, shutdown.ID, model.DeliveryProcessing)
	cancel1()
	cancel2()
	wg.Wait()
	var attempt model.DeliveryAttempt
	if err := db.Where("delivery_id = ?", shutdown.ID).Order("attempt_no DESC").First(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	if attempt.Status != model.AttemptUnknown {
		t.Errorf("graceful cancellation attempt=%s, want UNKNOWN", attempt.Status)
	}
	if err := db.Exec("UPDATE deliveries SET status='FAILED', worker_id=NULL, lease_until=NULL, claim_token=NULL WHERE id=?", shutdown.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func TestTransientEventLookupFailure(t *testing.T) {
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	defer receiver.Close()
	d := e2eDelivery(t, db, app, receiver.URL, 3, 100)
	injected := false
	if err := db.Callback().Query().Before("gorm:query").Register("day5:event-error", func(tx *gorm.DB) {
		if tx.Statement.Table == "events" && !injected {
			injected = true
			tx.AddError(errors.New("injected transient event query error"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	cfg := config.WorkerConfig{Count: 1, ChannelCapacity: 0, BatchSize: 1, PollInterval: 10 * time.Millisecond, ShutdownTimeout: time.Second, ForceShutdownTimeout: time.Second, RetryBaseDelay: 10 * time.Second, RetryMaxDelay: 10 * time.Second, LeaseBuffer: time.Second, RecoveryBatchSize: 1}
	client := webhook.NewWebhookClient([]string{receiver.URL}, config.HTTPConfig{DialTimeout: time.Second})
	defer client.Close()
	w := NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var fresh model.Delivery
		if err := db.First(&fresh, d.ID).Error; err != nil {
			t.Fatal(err)
		}
		if fresh.Status == model.DeliveryFailed {
			t.Error("transient EventRepository failure made delivery FAILED")
			return
		}
		if fresh.Status == model.DeliveryRetrying {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("event lookup failure did not reach a terminal or retry state")
}

func TestWorkerChildProcess(t *testing.T) {
	if os.Getenv("EVENTRELAY_WORKER_CHILD") != "1" {
		return
	}
	db := e2eDB(t)
	endpoint := os.Getenv("EVENTRELAY_CHILD_ENDPOINT")
	if endpoint == "" {
		t.Fatal("missing child endpoint")
	}
	cfg := config.WorkerConfig{Count: 1, ChannelCapacity: 0, BatchSize: 1, PollInterval: 10 * time.Millisecond, ShutdownTimeout: time.Second, ForceShutdownTimeout: time.Second, RetryBaseDelay: 10 * time.Millisecond, RetryMaxDelay: 10 * time.Millisecond, LeaseBuffer: time.Second, RecoveryBatchSize: 1}
	client := webhook.NewWebhookClient([]string{endpoint}, config.HTTPConfig{DialTimeout: time.Second})
	defer client.Close()
	NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, cfg).Run(context.Background())
}

func TestWorkerProcessKillAndRestart(t *testing.T) {
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	var calls atomic.Int32
	firstRequest := make(chan struct{})
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(firstRequest)
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		w.WriteHeader(200)
	}))
	defer func() { receiver.CloseClientConnections(); receiver.Close() }()
	d := e2eDelivery(t, db, app, receiver.URL, 3, 1000)
	start := func() *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestWorkerChildProcess$")
		cmd.Env = append(os.Environ(), "EVENTRELAY_WORKER_CHILD=1", "EVENTRELAY_CHILD_ENDPOINT="+receiver.URL)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	first := start()
	defer func() {
		if first.ProcessState == nil {
			_ = first.Process.Kill()
			_ = first.Wait()
		}
	}()
	pollDelivery(t, db, d.ID, model.DeliveryProcessing)
	select {
	case <-firstRequest:
	case <-time.After(3 * time.Second):
		t.Fatal("first worker never sent request")
	}
	if err := first.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = first.Wait()
	if err := db.Exec("UPDATE deliveries SET lease_until=clock_timestamp()-interval '1 second' WHERE id=?", d.ID).Error; err != nil {
		t.Fatal(err)
	}
	second := start()
	defer func() { _ = second.Process.Kill(); _ = second.Wait() }()
	got := pollDelivery(t, db, d.ID, model.DeliverySuccess)
	if got.AttemptCount != 2 {
		t.Errorf("after restart attempts=%d, want 2", got.AttemptCount)
	}
	var old model.DeliveryAttempt
	if err := db.Where("delivery_id=? AND attempt_no=1", d.ID).First(&old).Error; err != nil {
		t.Fatal(err)
	}
	if old.Status != model.AttemptUnknown {
		t.Errorf("killed worker attempt=%s, want UNKNOWN", old.Status)
	}
}

func TestPostgresTemporaryOutageAndRecovery(t *testing.T) {
	container := os.Getenv("EVENTRELAY_FAULT_CONTAINER")
	if container == "" {
		t.Skip("EVENTRELAY_FAULT_CONTAINER is unset")
	}
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	var calls atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(200) }))
	defer receiver.Close()
	d := e2eDelivery(t, db, app, receiver.URL, 2, 100)
	client := webhook.NewWebhookClient([]string{receiver.URL}, config.HTTPConfig{DialTimeout: time.Second})
	defer client.Close()
	cfg := config.WorkerConfig{Count: 1, ChannelCapacity: 0, BatchSize: 1, PollInterval: 10 * time.Millisecond, ShutdownTimeout: time.Second, ForceShutdownTimeout: time.Second, RetryBaseDelay: 10 * time.Millisecond, RetryMaxDelay: 10 * time.Millisecond, LeaseBuffer: time.Second, RecoveryBatchSize: 1}
	w := NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, cfg)
	docker := func(action string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, "docker", action, container).CombinedOutput()
		if err != nil {
			return fmt.Errorf("docker %s %s: %w: %s", action, container, err, output)
		}
		return nil
	}
	if err := docker("pause"); err != nil {
		t.Fatal(err)
	}
	paused := true
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() {
		if paused {
			_ = docker("unpause")
		}
		cancel()
		<-done
	}()
	select {
	case <-time.After(5500 * time.Millisecond):
	case <-done:
		t.Fatal("worker exited during database outage")
	}
	if calls.Load() != 0 {
		t.Errorf("receiver called while database paused: %d", calls.Load())
	}
	if err := docker("unpause"); err != nil {
		t.Fatal(err)
	}
	paused = false
	got := pollDelivery(t, db, d.ID, model.DeliverySuccess)
	if got.AttemptCount != 1 || calls.Load() != 1 {
		t.Errorf("after database recovery attempts=%d receiver calls=%d", got.AttemptCount, calls.Load())
	}
}

func TestSensitiveEndpointErrorsAreNotLogged(t *testing.T) {
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { conn, _, _ := w.(http.Hijacker).Hijack(); conn.Close() }))
	defer receiver.Close()
	endpoint := receiver.URL + "?secret=day5-sensitive-value"
	d := e2eDelivery(t, db, app, endpoint, 1, 100)
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)
	cfg := config.WorkerConfig{LeaseBuffer: time.Second}
	client := webhook.NewWebhookClient([]string{endpoint}, config.HTTPConfig{DialTimeout: time.Second})
	defer client.Close()
	worker := NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, cfg)
	worker.process(context.Background(), d)
	if strings.Contains(logs.String(), "day5-sensitive-value") || strings.Contains(logs.String(), receiver.URL) {
		t.Fatalf("endpoint leaked in logs: %s", logs.String())
	}
	var a model.DeliveryAttempt
	if err := db.Where("delivery_id=?", d.ID).First(&a).Error; err != nil {
		t.Fatal(err)
	}
	if a.ErrorMessage == nil || strings.Contains(*a.ErrorMessage, "day5-sensitive-value") {
		t.Fatal("unsafe persistent error")
	}
}

func TestEventLookupCancellationBeforeSend(t *testing.T) {
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	var calls atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(200) }))
	defer receiver.Close()
	d := e2eDelivery(t, db, app, receiver.URL, 3, 100)
	if err := db.Callback().Query().Before("gorm:query").Register("day5:cancel-event", func(tx *gorm.DB) {
		if tx.Statement.Table == "events" {
			tx.AddError(context.Canceled)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove("day5:cancel-event")
	client := webhook.NewWebhookClient([]string{receiver.URL}, config.HTTPConfig{DialTimeout: time.Second})
	defer client.Close()
	worker := NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, config.WorkerConfig{LeaseBuffer: time.Second})
	worker.process(context.Background(), d)
	got := pollDelivery(t, db, d.ID, model.DeliveryFailed)
	if calls.Load() != 0 || got.AttemptCount != 1 {
		t.Fatal("canceled event lookup sent HTTP or retried")
	}
	var a model.DeliveryAttempt
	db.Where("delivery_id=?", d.ID).First(&a)
	if a.Status != model.AttemptFailed || a.ErrorMessage == nil || *a.ErrorMessage != "投递任务已取消" {
		t.Fatalf("wrong cancellation semantics: %+v", a)
	}
}

func TestResponseBodyTimeoutKeepsSuccess(t *testing.T) {
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	var calls atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer receiver.Close()
	d := e2eDelivery(t, db, app, receiver.URL, 3, 30)
	client := webhook.NewWebhookClient([]string{receiver.URL}, config.HTTPConfig{DialTimeout: time.Second})
	defer client.Close()
	worker := NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, config.WorkerConfig{LeaseBuffer: time.Second})
	worker.process(context.Background(), d)
	got := pollDelivery(t, db, d.ID, model.DeliverySuccess)
	var a model.DeliveryAttempt
	db.Where("delivery_id=?", d.ID).First(&a)
	if calls.Load() != 1 || got.AttemptCount != 1 || a.Status != model.AttemptSuccess || a.ErrorMessage == nil || *a.ErrorMessage != "响应体读取失败或超限" {
		t.Fatalf("response body timeout inconsistent: %+v", a)
	}
}

func TestTransientEventLookupRespectsMaxAttempts(t *testing.T) {
	db := e2eDB(t)
	app, _ := e2eApp(t, db)
	d := e2eDelivery(t, db, app, "http://127.0.0.1:1", 2, 100)
	if err := db.Callback().Query().Before("gorm:query").Register("day5:always-event-error", func(tx *gorm.DB) {
		if tx.Statement.Table == "events" {
			tx.AddError(errors.New("temporary database unavailable"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove("day5:always-event-error")
	client := webhook.NewWebhookClient(nil, config.HTTPConfig{})
	defer client.Close()
	worker := NewDeliveryWorker(repository.NewDeliveryRepository(db), repository.NewEventRepository(db), client, config.WorkerConfig{LeaseBuffer: time.Second})
	worker.process(context.Background(), d)
	pollDelivery(t, db, d.ID, model.DeliveryRetrying)
	worker.process(context.Background(), d)
	got := pollDelivery(t, db, d.ID, model.DeliveryFailed)
	worker.process(context.Background(), d)
	var count int64
	db.Model(&model.DeliveryAttempt{}).Where("delivery_id=?", d.ID).Count(&count)
	if got.AttemptCount != 2 || count != 2 {
		t.Fatalf("max attempts exceeded: %+v count=%d", got, count)
	}
}
