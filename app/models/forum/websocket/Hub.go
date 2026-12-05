package wsmodel

import "sync"

type Hub struct {
	Mu      sync.RWMutex
	Clients map[*Client]struct{}
	ByTopic map[int64]map[*Client]struct{}
}