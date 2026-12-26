package main

import (
	"errors"
	"testing"
)

type memoryVault struct {
	data []byte
	err  error
}

func (v *memoryVault) load() ([]byte, error)  { return v.data, v.err }
func (v *memoryVault) save(data []byte) error { v.data = data; return v.err }
func (v *memoryVault) forget() error          { v.data = nil; return v.err }

func TestRememberOnlySuccessfulLogin(t *testing.T) {
	var store memoryVault
	calls := 0
	prompt := func() (credentials, error) { calls++; return credentials{"user", "dummy !中文"}, nil }
	first, save, err := prepareCredentials(&store, prompt)
	if err != nil || len(store.data) != 0 || calls != 1 {
		t.Fatal("saved before authentication", err)
	}
	save()
	if len(store.data) == 0 {
		t.Fatal("no item")
	}
	next, _, err := prepareCredentials(&store, prompt)
	if err != nil || next != first || calls != 1 {
		t.Fatal("stored login not reused", err)
	}
	if err := store.forget(); err != nil {
		t.Fatal(err)
	}
	_, _, err = prepareCredentials(&store, prompt)
	if err != nil || calls != 2 {
		t.Fatal("forget did not reset prompt", err)
	}
}
func TestVaultErrorNeverOverwrites(t *testing.T) {
	store := &memoryVault{err: errors.New("denied")}
	_, _, err := prepareCredentials(store, func() (credentials, error) {
		t.Fatal("vault denied: do not replace saved item")
		return credentials{}, nil
	})
	if err == nil {
		t.Fatal("access failure ignored")
	}
}

func TestKeychainScope(t *testing.T) {
	for _, c := range []struct {
		host    string
		port    int
		bind    string
		allowed bool
	}{
		{"vpn.htu.edu.cn", 443, "127.0.0.1:1080", true},
		{"vpn.htu.edu.cn", 444, "127.0.0.1:1080", false},
		{"example.org", 443, "127.0.0.1:1080", false},
		{"vpn.htu.edu.cn", 443, "0.0.0.0:1080", false},
	} {
		if keychainAllowed(c.host, c.port, c.bind) != c.allowed {
			t.Fatal("unexpected keychain scope", c.host, c.port, c.bind)
		}
	}
}
