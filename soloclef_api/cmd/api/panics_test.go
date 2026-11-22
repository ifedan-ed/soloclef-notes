package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
)

// A panic is one ERROR line with its value, request and stack, and the
// request still ends as net/http ends a panicking one: aborted.
func TestAPanicIsLoggedAndTheRequestAborted(t *testing.T) {
	var log bytes.Buffer
	handler := panicRecovery{Logger: slog.New(slog.NewJSONHandler(&log, nil))}.Wrap(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("nil map") }))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/notebooks", nil)
	request = request.WithContext(requestcontext.WithID(request.Context(), "req_0123456789ab"))

	func() {
		defer func() {
			if recovered := recover(); recovered != http.ErrAbortHandler {
				t.Fatalf("the request ended with %v, want http.ErrAbortHandler", recovered)
			}
		}()
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}()

	var line map[string]any
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON line: %q", log.String())
	}
	if line["level"] != "ERROR" || line["msg"] != "a request panicked" || line["panic"] != "nil map" ||
		line["request_id"] != "req_0123456789ab" || line["path"] != "/api/v1/notebooks" || line["stack"] == "" {
		t.Fatalf("logged %v", line)
	}
}

// A deliberate abort is passed on without a line.
func TestADeliberateAbortIsNotLogged(t *testing.T) {
	var log bytes.Buffer
	handler := panicRecovery{Logger: slog.New(slog.NewJSONHandler(&log, nil))}.Wrap(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	func() {
		defer func() { _ = recover() }()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	if log.Len() != 0 {
		t.Fatalf("logged %q", log.String())
	}
}
