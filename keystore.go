package gorelease

import (
	"errors"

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
