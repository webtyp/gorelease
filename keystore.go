package gorelease

import (
	"errors"

	gitmod "webtyp.com/git"
	"webtyp.com/keyring"
)

// legacyKeyringService is where gorelease kept the signing key before it moved to the person's keyring.
const legacyKeyringService = "gorelease"

// OpenKeyStore opens the person's keyring (keyring.PersonalService), the one store of the signing key shared by
// the gorelease CLI and webtyp/app DEPLOY. A key found only in the keyring older gorelease versions used is moved
// there first, never recreated: every server already trusts its update.pub.
// Example: kr, err := gorelease.OpenKeyStore(auto.Provider())
func OpenKeyStore(p keyring.Provider) (KeyStore, error) {
	personal, err := keyring.NewKeyring(keyring.PersonalService, p)
	if err != nil {
		return nil, err
	}
	if _, err := personal.Get(SigningKey); err == nil {
		return personal, nil
	} else if !errors.Is(err, keyring.ErrNotFound) {
		return nil, err
	}
	legacy := keyring.OpenKeyring(legacyKeyringService, p)
	val, err := legacy.Get(SigningKey)
	if errors.Is(err, keyring.ErrNotFound) {
		return personal, nil
	}
	if err != nil {
		return nil, err
	}
	if err := personal.Set(SigningKey, val); err != nil {
		return nil, err
	}
	if err := legacy.Delete(SigningKey); err != nil {
		return nil, err
	}
	return personal, nil
}

// RegistryToken is the token docker push signs in to ghcr.io with: GH_TOKEN/GITHUB_TOKEN in CI, otherwise webtyp's
// own write:packages token in store (D38). The first time, it opens the browser on GitHub's device page, logs the
// code through log and waits for the person's «Authorize»; the gh session is never touched.
// Example: deps := gorelease.AppDeps{Token: func() (string, error) { return gorelease.RegistryToken(kr, log) }}
func RegistryToken(store KeyStore, log func(...any)) (string, error) {
	if tok := ciToken(); tok != "" {
		return tok, nil
	}
	if store == nil {
		return "", ErrNoKeyStore
	}
	auth := gitmod.NewGitHubOAuth()
	auth.SetStore(store)
	auth.SetLog(log)
	return auth.PackagesToken()
}

// hasRegistryToken reports whether a push would need the person's authorization first.
func hasRegistryToken(store KeyStore) (bool, error) {
	if ciToken() != "" {
		return true, nil
	}
	_, err := store.Get(gitmod.PackagesTokenKey)
	if errors.Is(err, keyring.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
