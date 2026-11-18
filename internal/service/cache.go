package service

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type permissionCacheEntry struct {
	permissions map[string]struct{}
	expiresAt   time.Time
}

type permissionCache struct {
	mu      sync.RWMutex
	entries map[string]permissionCacheEntry
	ttl     time.Duration
}

func newPermissionCache(ttl time.Duration) *permissionCache {
	return &permissionCache{
		entries: make(map[string]permissionCacheEntry),
		ttl:     ttl,
	}
}

func (c *permissionCache) get(organizationID, internalID uuid.UUID) (map[string]struct{}, bool) {
	key := cacheKey(organizationID, internalID)

	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		c.mu.Lock()
		delete(c.entries, key)
		c.mu.Unlock()
		return nil, false
	}
	return entry.permissions, true
}

func (c *permissionCache) set(organizationID, internalID uuid.UUID, permissions map[string]struct{}) {
	c.mu.Lock()
	c.entries[cacheKey(organizationID, internalID)] = permissionCacheEntry{
		permissions: permissions,
		expiresAt:   time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
}

func (c *permissionCache) invalidateOrganization(organizationID uuid.UUID) {
	prefix := organizationID.String() + "/"

	c.mu.Lock()
	for key := range c.entries {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(c.entries, key)
		}
	}
	c.mu.Unlock()
}

func cacheKey(organizationID, internalID uuid.UUID) string {
	return organizationID.String() + "/" + internalID.String()
}
