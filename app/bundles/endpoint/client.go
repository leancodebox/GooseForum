package endpoint

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// Pool keeps one transport per saved endpoint. Revision zero is an unsaved
// admin probe: its credentials and connections must not enter the shared pool.
type Pool struct {
	mu      sync.Mutex
	clients map[string]versionedClient
}

type versionedClient struct {
	revision uint64
	client   *http.Client
}

func (p *Pool) Client(id string, revision uint64, create func() (*http.Client, error)) (*http.Client, error) {
	if revision == 0 {
		return create()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	prev := p.clients[id]
	if prev.revision == revision {
		return prev.client, nil
	}
	client, err := create()
	if err != nil {
		return nil, err
	}
	if prev.client != nil {
		prev.client.CloseIdleConnections()
	}
	if p.clients == nil {
		p.clients = make(map[string]versionedClient)
	}
	p.clients[id] = versionedClient{revision, client}
	return client, nil
}

func (p *Pool) Reset(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, entry := range p.clients {
		entry.client.CloseIdleConnections()
	}
	clear(p.clients)
	return nil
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
