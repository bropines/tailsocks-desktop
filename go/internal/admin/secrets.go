package admin

import (
	"errors"
	"strings"
	"sync"
)

// Secrets keeps the token or key of each profile. A keychain can take the
// place of the memory. No implementation may write a secret to a file.
type Secrets interface {
	Get(profile string) (string, error) // "" for none
	Set(profile, secret string) error
	Delete(profile string) error
	Lasting() bool // they stay when the layer ends
}

type memory struct {
	mu  sync.Mutex
	all map[string]string
}

func (m *memory) Get(profile string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.all[profile], nil
}

func (m *memory) Set(profile, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.all == nil {
		m.all = map[string]string{}
	}
	m.all[profile] = secret
	return nil
}

func (m *memory) Delete(profile string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.all, profile)
	return nil
}

func (m *memory) Lasting() bool { return false }

const maxSecret = 4096

// checkSecret needs something that fits into a header. The error never repeats
// it.
func checkSecret(secret string) (string, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) > maxSecret || strings.ContainsFunc(secret, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", errors.New("this is no token or key: it is too long, or has spaces or other characters that none has")
	}
	return secret, nil
}

// keyID is the ID in a secret, as the list of keys shows it, or "". See
// AdminCredential.kt and HsApiKey.listedPrefixOf in Android (c2224f4b).
func keyID(kind, secret string) string {
	if kind == kindHeadscale {
		const prefix, length = "hskey-api-", 12
		if rest, ok := strings.CutPrefix(secret, prefix); ok {
			if len(rest) <= length+1 || rest[length] != '-' {
				return ""
			}
			return prefix + rest[:length] + "-***"
		}
		id, _, ok := strings.Cut(secret, ".")
		if !ok {
			return ""
		}
		return id
	}
	prefix := "tskey-api-"
	if kind == kindOAuth {
		prefix = "tskey-client-"
	}
	rest, ok := strings.CutPrefix(secret, prefix)
	if !ok {
		return ""
	}
	id, _, ok := strings.Cut(rest, "-")
	if !ok || !validID(id) {
		return ""
	}
	return id
}
