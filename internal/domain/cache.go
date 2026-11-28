package domain

import (
	"sync"
	"time"
)

// permissionCache caches effective permissions per (organization, user)
type permissionCache struct {
	mu      sync.RWMutex
	items   map[string]cachedSet
	ttl     time.Duration
}

type cachedSet struct {
	set     map[string]struct{}
	expires time.Time
}

func newPermissionCache(ttl time.Duration) *permissionCache {
	return &permissionCache{
		items: make(map[string]cachedSet),
		ttl:   ttl,
	}
}

func (c *permissionCache) Get(organizationID, internalID string) (map[string]struct{}, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	key := organizationID + "/" + internalID
	item, ok := c.items[key]
	if !ok || time.Now().After(item.expires) {
		return nil, false
	}
	return item.set, true
}

func (c *permissionCache) Set(organizationID, internalID string, set map[string]struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := organizationID + "/" + internalID
	c.items[key] = cachedSet{
		set:     set,
		expires: time.Now().Add(c.ttl),
	}
}

func (c *permissionCache) Invalidate(organizationID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.items {
		if len(key) >= len(organizationID) && key[:len(organizationID)] == organizationID {
			delete(c.items, key)
		}
	}
}

// Global cache instance
var PermissionCache = newPermissionCache(30 * time.Second)