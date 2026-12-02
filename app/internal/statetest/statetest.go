// Package statetest runs service tests with a temporary Badger deployment.
package statetest

import (
	"os"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
)

func Run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "gooseforum-state-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	preferences.Set("cache.driver", "memory")
	preferences.Set("badger.path", dir)
	if err := sharedcache.ConfigureFromPreferences(); err != nil {
		panic(err)
	}
	defer closer.CloseAll()
	return m.Run()
}
