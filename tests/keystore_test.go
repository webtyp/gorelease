package gorelease_test

import (
	"testing"

	"webtyp.com/gorelease"
	"webtyp.com/keyring"
)

// memProvider is an in-memory credential store: the edge a real OS keyring stands behind.
type memProvider struct{ data map[string]string }

func newMemProvider() *memProvider { return &memProvider{data: map[string]string{}} }

func (m *memProvider) Set(service, user, password string) error {
	m.data[service+"/"+user] = password
	return nil
}

func (m *memProvider) Get(service, user string) (string, error) {
	v, ok := m.data[service+"/"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memProvider) Delete(service, user string) error {
	delete(m.data, service+"/"+user)
	return nil
}

func (m *memProvider) DeleteAll(service string) error { return nil }

func TestKeyStore_MovesTheLegacyKey(t *testing.T) {
	p := newMemProvider()
	legacy := keyring.OpenKeyring("gorelease", p)
	pubOld, _, err := gorelease.EnsureSigningKey(legacy)
	if err != nil {
		t.Fatal(err)
	}

	store, err := gorelease.OpenKeyStore(p)
	if err != nil {
		t.Fatal(err)
	}
	pub, _, err := gorelease.EnsureSigningKey(store)
	if err != nil {
		t.Fatal(err)
	}
	if string(pub) != string(pubOld) {
		t.Fatal("OpenKeyStore created a new signing key; servers trust the old update.pub")
	}
	if _, err := keyring.OpenKeyring(keyring.PersonalService, p).Get(gorelease.SigningKey); err != nil {
		t.Fatalf("key not in the personal keyring: %v", err)
	}
	if _, err := legacy.Get(gorelease.SigningKey); err != keyring.ErrNotFound {
		t.Fatalf("key left in the legacy keyring: %v", err)
	}
}

func TestKeyStore_KeepsThePersonalKey(t *testing.T) {
	p := newMemProvider()
	personal := keyring.OpenKeyring(keyring.PersonalService, p)
	pubPersonal, _, err := gorelease.EnsureSigningKey(personal)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := gorelease.EnsureSigningKey(keyring.OpenKeyring("gorelease", p)); err != nil {
		t.Fatal(err)
	}
	store, err := gorelease.OpenKeyStore(p)
	if err != nil {
		t.Fatal(err)
	}
	pub, _, err := gorelease.EnsureSigningKey(store)
	if err != nil {
		t.Fatal(err)
	}
	if string(pub) != string(pubPersonal) {
		t.Fatal("OpenKeyStore replaced the personal key with the legacy one")
	}
}
