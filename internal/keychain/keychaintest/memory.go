package keychaintest

import (
	"slices"
	"sync"

	"github.com/fascari/personal-translator/internal/keychain"
)

type (
	Memory struct {
		mu      sync.Mutex
		secrets map[string][]byte
	}
)

func NewMemory() *Memory {
	return &Memory{secrets: make(map[string][]byte)}
}

func (m *Memory) Fetch(account string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	secret, ok := m.secrets[account]
	if !ok {
		return nil, keychain.ErrNotFound
	}
	return slices.Clone(secret), nil
}

func (m *Memory) Save(account string, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.secrets[account] = slices.Clone(secret)
	return nil
}

func (m *Memory) Delete(account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.secrets, account)
	return nil
}
