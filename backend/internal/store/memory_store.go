package store

import (
	"sync"
	"time"
)

type memoryToken struct {
	token     string
	expiresAt time.Time
}

type memoryStore struct {
	// Map of userID -> list of tokens
	tokens map[uint][]memoryToken
	mu     sync.RWMutex
}

// NewMemoryStore creates a thread-safe in-memory token store with background garbage collection.
func NewMemoryStore() TokenStore {
	store := &memoryStore{
		tokens: make(map[uint][]memoryToken),
	}
	go store.cleanupRoutine()
	return store
}

func (m *memoryStore) SaveRefreshToken(userID uint, token string, expiresIn time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.tokens[userID] = append(m.tokens[userID], memoryToken{
		token:     token,
		expiresAt: time.Now().Add(expiresIn),
	})
	return nil
}

func (m *memoryStore) ValidateRefreshToken(userID uint, token string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	userTokens, exists := m.tokens[userID]
	if !exists {
		return false, nil
	}

	for _, t := range userTokens {
		if t.token == token {
			if time.Now().After(t.expiresAt) {
				return false, nil
			}
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) RevokeRefreshToken(userID uint, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	userTokens, exists := m.tokens[userID]
	if !exists {
		return nil
	}

	var activeTokens []memoryToken
	for _, t := range userTokens {
		if t.token != token {
			activeTokens = append(activeTokens, t)
		}
	}

	if len(activeTokens) == 0 {
		delete(m.tokens, userID)
	} else {
		m.tokens[userID] = activeTokens
	}
	return nil
}

func (m *memoryStore) RevokeAllUserTokens(userID uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, userID)
	return nil
}

func (m *memoryStore) cleanupRoutine() {
	for {
		time.Sleep(1 * time.Hour)
		m.mu.Lock()
		now := time.Now()
		for userID, userTokens := range m.tokens {
			var activeTokens []memoryToken
			for _, t := range userTokens {
				if now.Before(t.expiresAt) {
					activeTokens = append(activeTokens, t)
				}
			}
			if len(activeTokens) == 0 {
				delete(m.tokens, userID)
			} else {
				m.tokens[userID] = activeTokens
			}
		}
		m.mu.Unlock()
	}
}
