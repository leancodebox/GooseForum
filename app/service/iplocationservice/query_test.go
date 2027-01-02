package iplocationservice

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

type slowProvider struct{ started, release, closed chan struct{} }

func (p *slowProvider) Lookup(context.Context, netip.Addr) (*iplocation.Location, error) {
	close(p.started)
	<-p.release
	return &iplocation.Location{CountryCode: "US"}, nil
}
func (p *slowProvider) Close() error { close(p.closed); return nil }

func TestRetireProviderWhileLookupRuns(t *testing.T) {
	p := &slowProvider{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	var r runtime
	r.swap(p, "old", "ready")
	done := make(chan struct{})
	go func() {
		defer close(done)
		loc, err := r.lookup(t.Context(), "8.8.8.8")
		if err != nil || loc == nil {
			t.Error("lost lookup")
		}
	}()
	<-p.started
	disabled := make(chan struct{})
	go func() { r.configure(pageConfig.IPLocationConfig{}, nil); close(disabled) }()
	select {
	case <-disabled:
	case <-time.After(time.Second):
		t.Error("switch blocked by lookup")
	}
	select {
	case <-p.closed:
		t.Error("closed a provider in use")
	default:
	}
	close(p.release)
	<-done
	<-disabled
	select {
	case <-p.closed:
	default:
		t.Error("retired provider leaked")
	}
}
