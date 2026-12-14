package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidJSONIsRejected(t *testing.T) {
	for _, body := range []string{"{", "null", "not json"} {
		t.Run(body, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/webhook/success", strings.NewReader(body))
			response := httptest.NewRecorder()
			if err := saveRecord(response, request); err == nil {
				t.Fatalf("saveRecord(%q) returned nil error", body)
			}
		})
	}
}

func TestOversizePreservesMaxBytesError(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/success", strings.NewReader(strings.Repeat("x", MaxRequestBodySize+1)))
	var sizeError *http.MaxBytesError
	if err := saveRecord(httptest.NewRecorder(), request); !errors.As(err, &sizeError) {
		t.Fatalf("lost size error type: %v", err)
	}
	response := httptest.NewRecorder()
	successHandler(response, httptest.NewRequest(http.MethodPost, "/success", strings.NewReader(strings.Repeat("x", MaxRequestBodySize+1))))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize status %d", response.Code)
	}
}
