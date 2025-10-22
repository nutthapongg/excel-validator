// internal/rules/watcher.go
package rules

import (
	"os"
	"sync"
	"time"
)

type AtomicRuleSet struct {
	mu sync.RWMutex
	rs *RuleSet
}

func (a *AtomicRuleSet) Get() *RuleSet {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.rs
}
func (a *AtomicRuleSet) Set(rs *RuleSet) {
	a.mu.Lock()
	a.rs = rs
	a.mu.Unlock()
}

type ReloadFunc func(*RuleSet)

func WatchRulesFile(path string, isYAML bool, interval time.Duration, onReload ReloadFunc, store *AtomicRuleSet) {
	var lastMod time.Time
	_ = tryLoadOnce(path, isYAML, store, onReload, &lastMod)

	tk := time.NewTicker(interval)
	go func() {
		defer tk.Stop()
		for range tk.C {
			_ = tryLoadOnce(path, isYAML, store, onReload, &lastMod)
		}
	}()
}

func tryLoadOnce(path string, isYAML bool, store *AtomicRuleSet, onReload ReloadFunc, lastMod *time.Time) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.ModTime().After(*lastMod) { // เปลี่ยนจริง
		var rs *RuleSet
		if isYAML {
			rs, err = LoadYAML(path)
		} else {
			rs, err = LoadJSON(path)
		}
		if err != nil {
			return err
		}
		store.Set(rs)
		*lastMod = fi.ModTime()
		if onReload != nil {
			onReload(rs)
		}
	}
	return nil
}
