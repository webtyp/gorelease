package gorelease_test

import (
	"testing"

	"webtyp.com/deploy"
	"webtyp.com/gorelease"
	"webtyp.com/keyring"
)

type mapKeyStore map[string]string

func (m mapKeyStore) Get(key string) (string, error) {
	v, ok := m[key]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m mapKeyStore) Set(key, value string) error {
	m[key] = value
	return nil
}

func (m mapKeyStore) Delete(key string) error {
	delete(m, key)
	return nil
}

func TestCI_Validation(t *testing.T) {
	store := make(mapKeyStore)
	_, err := gorelease.NewCI(gorelease.CIConfig{RootDir: "", KeyStore: store})
	if err == nil {
		t.Fatal("expected error on empty RootDir")
	}

	_, err = gorelease.NewCI(gorelease.CIConfig{RootDir: ".", KeyStore: nil})
	if err == nil {
		t.Fatal("expected error on nil KeyStore")
	}
}

func TestCI_Check_KeyAndGit(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	store := make(mapKeyStore)
	ci, err := gorelease.NewCI(gorelease.CIConfig{
		RootDir:  ".",
		KeyStore: store,
		GitCmd: func(dir string, args ...string) (string, error) {
			if len(args) > 0 && args[0] == "status" {
				return " M file.go\n", nil
			}
			if len(args) > 0 && args[0] == "tag" {
				return "", nil
			}
			return "", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	missing, err := ci.Check(deploy.Plan{}, deploy.Job{})
	if err != nil {
		t.Fatal(err)
	}
	// Expected: key and GitHub permission to publish images (FixAutomatic), dirty tree and no tag (FixManual)
	if len(missing) != 4 {
		t.Fatalf("expected 4 missing items, got %d: %+v", len(missing), missing)
	}
	if missing[1].Item != "GitHub permission to publish images" || missing[1].Fix != deploy.FixAutomatic {
		t.Fatalf("the permission to push images must be an automatic fix (D38), got %+v", missing[1])
	}

	// In CI the runner's token is the permission; Provision then only creates the signing key.
	t.Setenv("GH_TOKEN", "ci-token")
	// Run Provision: creates signing key
	if err := ci.Provision(deploy.Plan{}, deploy.Job{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store[gorelease.SigningKey]; !ok {
		t.Fatal("signing key was not provisioned in store")
	}

	// Clean git status & valid tag
	ciClean, _ := gorelease.NewCI(gorelease.CIConfig{
		RootDir:  ".",
		KeyStore: store,
		GitCmd: func(dir string, args ...string) (string, error) {
			if len(args) > 0 && args[0] == "status" {
				return "", nil
			}
			if len(args) > 0 && args[0] == "tag" {
				return "v1.0.0\n", nil
			}
			return "", nil
		},
	})
	missing, err = ciClean.Check(deploy.Plan{}, deploy.Job{})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("expected 0 missing items on clean tree with key and tag, got %+v", missing)
	}
}

func TestCI_Status(t *testing.T) {
	store := make(mapKeyStore)
	ci, _ := gorelease.NewCI(gorelease.CIConfig{RootDir: ".", KeyStore: store})
	st, err := ci.Status(deploy.Run{ID: "v1.0.0"})
	if err != nil || st != deploy.RunSucceeded {
		t.Fatalf("expected RunSucceeded, got %v, err: %v", st, err)
	}
}
