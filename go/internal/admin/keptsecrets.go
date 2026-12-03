package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// keptSecrets is the memory, and for the profiles that ask for it (F130) also
// the system's password store. A secret in the store is bound to the server
// and the SOCKS5 proxy it was entered for: it is only used if they are the
// same. The store is never read for a profile that did not ask, and what it
// holds is never copied to a file, a log or an error.
type keptSecrets struct {
	mem   *memory
	store passwordStore

	mu   sync.Mutex
	keep map[string]string // profile ID -> binding of its token; only profiles that keep
	sock map[string]string // profile ID -> binding of its proxy password
}

func newKeptSecrets(store passwordStore) *keptSecrets {
	return &keptSecrets{mem: &memory{}, store: store, keep: map[string]string{}, sock: map[string]string{}}
}

// bindToken and bindSocks say what a stored secret is for.
func (p Profile) bindToken() string {
	return strings.Join([]string{"token", p.Kind, p.URL, p.Tailnet, p.ClientID}, "\n")
}
func (p Profile) bindSocks() string {
	return strings.Join([]string{"socks", p.Via, p.SocksAddress, p.SocksUser}, "\n")
}

// setProfiles tells which profiles keep their secrets. It needs no lock of
// the console.
func (k *keptSecrets) setProfiles(all []Profile) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.keep, k.sock = map[string]string{}, map[string]string{}
	for _, p := range all {
		if p.Keep {
			k.keep[p.ID], k.sock[p.ID] = p.bindToken(), p.bindSocks()
		}
	}
}

// binding is "" and false if the secret under key is not kept.
func (k *keptSecrets) binding(key string) (string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if id, ok := strings.CutSuffix(key, "/socks"); ok {
		b, kept := k.sock[id]
		return b, kept
	}
	b, kept := k.keep[key]
	return b, kept
}

type keptValue struct {
	Bind   string `json:"bind"`
	Secret string `json:"secret"`
}

func (k *keptSecrets) Get(key string) (string, error) {
	if v, _ := k.mem.Get(key); v != "" {
		return v, nil
	}
	bind, kept := k.binding(key)
	if !kept {
		return "", nil
	}
	raw, err := k.store.Get(key)
	if errors.Is(err, ErrNotFound) {
		return "", nil // the store says it has none
	}
	if err != nil {
		return "", fmt.Errorf("the system password store cannot be read: %w", err)
	}
	var v keptValue
	if json.Unmarshal([]byte(raw), &v) != nil || v.Secret == "" {
		return "", errors.New("the system password store holds an entry that cannot be used: enter the secret again")
	}
	if v.Bind != bind {
		return "", errors.New("the secret in the system password store is for another server or proxy, so it was not used: enter it again")
	}
	k.mem.Set(key, v.Secret)
	return v.Secret, nil
}

func (k *keptSecrets) Set(key, secret string) error {
	k.mem.Set(key, secret)
	bind, kept := k.binding(key)
	if !kept {
		return nil
	}
	return k.put(key, bind, secret)
}

func (k *keptSecrets) put(key, bind, secret string) error {
	b, err := json.Marshal(keptValue{Bind: bind, Secret: secret})
	if err != nil {
		return err
	}
	if err := k.store.Set(key, string(b)); err != nil {
		return fmt.Errorf("it is only kept until the layer ends, the system password store refused it: %w", err)
	}
	return nil
}

func (k *keptSecrets) Delete(key string) error {
	k.mem.Delete(key)
	if _, kept := k.binding(key); !kept {
		return nil
	}
	if err := k.store.Delete(key); err != nil {
		return fmt.Errorf("the entry in the system password store was not deleted: %w", err)
	}
	return nil
}

func (k *keptSecrets) Lasting() bool { return false }

// keepOn writes what the memory has of the profile to the store. Nothing in
// memory is not an error: the secret is then kept when it is entered.
func (k *keptSecrets) keepOn(p Profile) error {
	for _, e := range []struct{ key, bind string }{{p.ID, p.bindToken()}, {socksSecret(p.ID), p.bindSocks()}} {
		if v, _ := k.mem.Get(e.key); v != "" {
			if err := k.put(e.key, e.bind, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepOff deletes both entries. It tries both and tells all that failed.
func (k *keptSecrets) keepOff(p Profile) error {
	var errs []error
	for _, key := range []string{p.ID, socksSecret(p.ID)} {
		if err := k.store.Delete(key); err != nil {
			errs = append(errs, fmt.Errorf("the entry in the system password store was not deleted: %w", err))
		}
	}
	return errors.Join(errs...)
}
