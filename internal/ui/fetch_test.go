package ui

import (
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

// TestAPageWaitsOnceForACluster: a cluster that does not answer costs Home and
// Installed the wait of one read, and not one for each of their reads.
func TestAPageWaitsOnceForACluster(t *testing.T) {
	const wait = 10 * time.Second
	for _, path := range []string{"/", "/?open=conditions", "/installed", "/installed?state=wrong"} {
		synctest.Test(t, func(t *testing.T) {
			s := mount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				time.Sleep(wait)
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(failedCluster))
			}))
			start := time.Now()
			if res := s.get(t, path); res.status != http.StatusServiceUnavailable {
				t.Errorf("%s: status %d, want 503", path, res.status)
			}
			if took := time.Since(start); took != wait {
				t.Errorf("%s took %s, want %s", path, took, wait)
			}
		})
	}
}

// TestAtOnce: every read has ended when it returns, no more than maxReads run
// together, and a read that panics does so in the caller.
func TestAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := make([]bool, 2*maxReads+1)
		reads := make([]func(), len(done))
		for i := range reads {
			reads[i] = func() {
				time.Sleep(time.Second)
				done[i] = true
			}
		}
		start := time.Now()
		atOnce(reads...)
		if took := time.Since(start); took != 3*time.Second {
			t.Errorf("%d reads took %s, want three turns of a second", len(reads), took)
		}
		for i, ok := range done {
			if !ok {
				t.Errorf("read %d had not ended", i)
			}
		}
	})
	defer func() {
		if got := fmt.Sprint(recover()); got != "broken" {
			t.Errorf("the caller caught %q, want the panic of the read", got)
		}
	}()
	atOnce(func() {}, func() { panic("broken") })
}
