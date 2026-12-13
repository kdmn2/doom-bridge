package dwm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetriesOn429(t *testing.T) {
	minWait = time.Millisecond
	defer func() { minWait = time.Second }()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"code":"rate_limited","detail":"Request budget exceeded"}`))
			return
		}
		w.Write([]byte(`{"categories":[],"tags":[],"games":[],"ports":[]}`))
	}))
	defer srv.Close()
	c := New(srv.URL, "tok")
	var waits int
	c.OnWait = func(string) { waits++ }
	if _, err := c.Taxonomy(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 || waits != 2 {
		t.Fatalf("calls=%d waits=%d", calls.Load(), waits)
	}
}

func TestGivesUpAfterRetries(t *testing.T) {
	minWait = time.Millisecond
	defer func() { minWait = time.Second }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := New(srv.URL, "tok")
	start := time.Now()
	_, err := c.Taxonomy(context.Background())
	if ae, ok := err.(*APIError); !ok || ae.Status != 429 {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("too slow")
	}
}

func TestRetryAfterParsing(t *testing.T) {
	if d := retryAfter("", 0); d != time.Second {
		t.Fatal(d)
	}
	if d := retryAfter("5", 0); d != 5*time.Second {
		t.Fatal(d)
	}
	if d := retryAfter("", 2); d != 4*time.Second {
		t.Fatal(d)
	}
	if d := retryAfter("9999", 0); d != maxWait {
		t.Fatal(d)
	}
}
