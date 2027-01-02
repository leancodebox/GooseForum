package endpoint

import (
	"net/http"
	"testing"
	"time"
)

func TestPoolDoesNotPublishStaleClient(t *testing.T) {
	for _, reset := range []bool{false, true} {
		var p Pool
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := p.Client("a", 1, func() (*http.Client, error) { close(started); <-release; return &http.Client{}, nil })
			done <- err
		}()
		<-started
		next := &http.Client{}
		fresh := make(chan error, 1)
		go func() {
			if reset {
				p.Reset(2)
				fresh <- nil
				return
			}
			_, err := p.Client("a", 2, func() (*http.Client, error) { return next, nil })
			fresh <- err
		}()
		select {
		case err := <-fresh:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(time.Second):
			t.Error("pool blocked on constructor")
		}
		close(release)
		if err := <-done; err == nil {
			t.Fatal("stale client published")
		}
		if reset && len(p.clients) != 0 || !reset && p.clients["a"].client != next {
			t.Fatal("wrong pool contents")
		}
	}
}
