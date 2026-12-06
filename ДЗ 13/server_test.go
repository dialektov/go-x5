package server

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSubmitSquares(t *testing.T) {
	srv := New(2)
	t.Cleanup(srv.Close)

	value, err := srv.Submit(context.Background(), 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if value != 16 {
		t.Fatalf("result = %d, want 16", value)
	}
}

func TestJobsEndpoint(t *testing.T) {
	srv := New(2)
	t.Cleanup(srv.Close)

	request := httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader(`{"n":5,"delay_ms":0}`))
	recorder := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]int
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["result"] != 25 {
		t.Fatalf("result = %d", payload["result"])
	}

	health := httptest.NewRecorder()
	srv.Handler().ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health = %d", health.Code)
	}
}

func TestListenAndServeStopsOnCancel(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()

	srv := New(1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.ListenAndServe(ctx, addr)
	}()

	var response *http.Response
	deadline := time.Now().Add(2 * time.Second)
	for {
		response, err = http.Get("http://" + addr + "/health")
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health = %d", response.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not return")
	}
}

func TestShutdownKeepsInFlightRequest(t *testing.T) {
	srv := New(1)
	t.Cleanup(srv.Close)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go httpServer.Serve(listener)

	result := make(chan int, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String() + "/slow?ms=200")
		if err != nil {
			result <- 0
			return
		}
		defer response.Body.Close()
		io.Copy(io.Discard, response.Body)
		result <- response.StatusCode
	}()

	time.Sleep(30 * time.Millisecond)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		t.Fatal(err)
	}
	if got := <-result; got != http.StatusOK {
		t.Fatalf("slow request status = %d", got)
	}
}

func TestCloseDoesNotLeakWorkers(t *testing.T) {
	cycle := func() {
		srv := New(4)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _ = srv.Submit(ctx, 3, 0)
		srv.Close()
	}
	cycle()
	time.Sleep(20 * time.Millisecond)
	baseline := runtime.NumGoroutine()
	cycle()
	time.Sleep(20 * time.Millisecond)
	if got := runtime.NumGoroutine(); got > baseline {
		t.Fatalf("goroutines = %d, baseline %d", got, baseline)
	}
}

func TestRejectedRequests(t *testing.T) {
	srv := New(1)
	t.Cleanup(srv.Close)
	handler := srv.Handler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/health", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("health method = %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/jobs", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("jobs method = %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader("{")))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", recorder.Code)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := srv.Submit(ctx, 1, 0); err == nil {
		t.Fatal("expected cancelled submit")
	}
}
