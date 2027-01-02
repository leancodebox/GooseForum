package endpoint

import (
	"errors"
	"net/http"
	"sync"
	"time"
)

// Pool keeps one transport per saved endpoint. Revision zero is an unsaved
// admin probe: its credentials and connections must not enter the shared pool.
type Pool struct {
	mu              sync.RWMutex
	generation      uint64
	minimumRevision uint64
	clients         map[string]versionedClient
}

type versionedClient struct {
	revision uint64
	client   *http.Client
}

func (p *Pool) Client(id string, revision uint64, create func() (*http.Client, error)) (*http.Client, error) {
	if revision == 0 {
		return create()
	}
	p.mu.RLock()
	prev, generation, minimum := p.clients[id], p.generation, p.minimumRevision
	p.mu.RUnlock()
	if revision < minimum || prev.revision > revision {
		return nil, errors.New("endpoint configuration changed")
	}
	if prev.revision == revision {
		return prev.client, nil
	}
	client, err := create()
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	current := p.clients[id]
	if generation != p.generation || current.revision >= revision {
		p.mu.Unlock()
		client.CloseIdleConnections()
		if current.revision == revision {
			return current.client, nil
		}
		return nil, errors.New("endpoint configuration changed")
	}
	if p.clients == nil {
		p.clients = make(map[string]versionedClient)
	}
	p.clients[id] = versionedClient{revision, client}
	p.mu.Unlock()
	if current.client != nil {
		current.client.CloseIdleConnections()
	}
	return client, nil
}

// Reset also fences requests holding old settings that have not started dialing yet.
func (p *Pool) Reset(revision uint64) {
	p.mu.Lock()
	old := p.clients
	p.clients = nil
	p.generation++
	p.minimumRevision = revision
	p.mu.Unlock()
	for _, entry := range old {
		entry.client.CloseIdleConnections()
	}
}

func NewClient(localOnly bool, idle int) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext:            Dial(localOnly),
			IdleConnTimeout:        60 * time.Second,
			MaxIdleConns:           idle,
			MaxIdleConnsPerHost:    idle,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
