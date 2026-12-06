package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type Server struct {
	jobs   chan job
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type job struct {
	n     int
	delay time.Duration
	out   chan int
}

func New(workers int) *Server {
	if workers < 1 {
		workers = 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv := &Server{
		jobs:   make(chan job, 32),
		ctx:    ctx,
		cancel: cancel,
	}
	for i := 0; i < workers; i++ {
		srv.wg.Add(1)
		go srv.worker(ctx)
	}
	return srv
}

func (s *Server) Close() {
	s.cancel()
	s.wg.Wait()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/jobs", s.handleJob)
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		ms, _ := strconv.Atoi(r.URL.Query().Get("ms"))
		if ms < 0 {
			ms = 0
		}
		timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			http.Error(w, "cancelled", http.StatusRequestTimeout)
		case <-timer.C:
			writeJSON(w, http.StatusOK, map[string]string{"status": "done"})
		}
	})
	return mux
}

func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		err := httpServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := httpServer.Shutdown(shutdownCtx)
	s.Close()
	return err
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		N       int `json:"n"`
		DelayMS int `json:"delay_ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if body.DelayMS < 0 {
		body.DelayMS = 0
	}

	value, err := s.Submit(r.Context(), body.N, time.Duration(body.DelayMS)*time.Millisecond)
	if err != nil {
		http.Error(w, "cancelled", http.StatusRequestTimeout)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"result": value})
}

func (s *Server) Submit(ctx context.Context, n int, delay time.Duration) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	out := make(chan int, 1)
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.ctx.Done():
		return 0, context.Canceled
	case s.jobs <- job{n: n, delay: delay, out: out}:
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.ctx.Done():
		return 0, context.Canceled
	case value := <-out:
		return value, nil
	}
}

func (s *Server) worker(ctx context.Context) {
	defer s.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case item := <-s.jobs:
			timer := time.NewTimer(item.delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				item.out <- item.n * item.n
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
