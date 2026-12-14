package webhook

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hbx286/event-relay/internal/config"
)

func testClient(endpoint string) *WebhookClient {
	return NewWebhookClient([]string{endpoint}, config.HTTPConfig{MaxIdleConns: 2, MaxIdleConnsPerHost: 2, MaxConnsPerHost: 2, DialTimeout: time.Second})
}

func TestHTTPStatusesAndNoRedirect(t *testing.T) {
	for _, status := range []int{200, 204, 400, 401, 429, 503, 302} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("wrong request: %s %s", r.Method, r.Header.Get("Content-Type"))
				}
				if status == 302 {
					w.Header().Set("Location", "/redirected")
				}
				w.WriteHeader(status)
			}))
			defer server.Close()
			client := testClient(server.URL)
			defer client.Close()
			result, err := client.Send(context.Background(), server.URL, []byte(`{}`), time.Second)
			if err != nil || result.StatusCode != status || calls != 1 {
				t.Fatalf("result=%+v err=%v calls=%d", result, err, calls)
			}
			if result.IsSuccess() != (status >= 200 && status < 300) {
				t.Fatalf("IsSuccess for %d", status)
			}
		})
	}
}

func TestResponseBodyLimitAndReadError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, strings.Repeat("x", MaxResponseBodySize+1))
	}))
	defer server.Close()
	client := testClient(server.URL)
	defer client.Close()
	result, err := client.Send(context.Background(), server.URL, nil, time.Second)
	if err == nil || result.StatusCode != 200 {
		t.Fatalf("oversize result=%+v err=%v", result, err)
	}
	client.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(failingReader{}), Header: make(http.Header)}, nil
	})
	result, err = client.Send(context.Background(), server.URL, nil, time.Second)
	if !errors.Is(err, errRead) || result.StatusCode != 200 {
		t.Fatalf("read failure result=%+v err=%v", result, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var errRead = errors.New("read failure")

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errRead }

func TestTimeoutConnectionFailureAndValidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	endpoint := server.URL
	client := testClient(endpoint)
	result, err := client.Send(context.Background(), endpoint, nil, 20*time.Millisecond)
	if !errors.Is(err, ErrTransport) || result.StatusCode != 0 {
		t.Fatalf("timeout result=%+v err=%v", result, err)
	}
	server.Close()
	result, err = client.Send(context.Background(), endpoint, nil, 100*time.Millisecond)
	if !errors.Is(err, ErrTransport) || result.StatusCode != 0 {
		t.Fatalf("connection failure result=%+v err=%v", result, err)
	}
	if _, err = client.Send(context.Background(), "http://invalid.local", nil, time.Second); !errors.Is(err, ErrEndpointNotAllowed) {
		t.Errorf("endpoint validation: %v", err)
	}
	if _, err = client.Send(context.Background(), endpoint, nil, 0); !errors.Is(err, ErrInvalidTimeout) {
		t.Errorf("timeout validation: %v", err)
	}
}

func TestCanceledBeforeSendAndHistoricalErrorRedaction(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := testClient("http://127.0.0.1:1?secret=hidden")
	defer client.Close()
	r, err := client.Send(ctx, "http://127.0.0.1:1?secret=hidden", nil, time.Second)
	if !errors.Is(err, context.Canceled) || r.RequestStarted {
		t.Fatalf("pre-send cancel: %+v %v", r, err)
	}
	for _, raw := range []string{"Post http://example.com?secret=hidden: network error", "HTTP 503 secret=hidden"} {
		safe := SafeStoredError(&raw)
		if strings.Contains(*safe, "hidden") {
			t.Fatal("historical secret exposed")
		}
	}
}

func TestResponseBodyErrorCategoryOverridesCancellation(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		got := SafeErrorMessage(errors.Join(ErrResponseBody, cause))
		if got != "响应体读取失败或超限" {
			t.Fatalf("body error mislabeled: %s", got)
		}
	}
}
