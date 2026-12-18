package vault

import (
	"crypto/hpke"
	"errors"
)

// Sharing: every user has a key pair. The key of a shared space is encrypted
// to each member's public key with HPKE (RFC 9180) and the hybrid KEM X-Wing,
// which combines X25519 with the post-quantum ML-KEM-768. Both come from the
// Go standard library.
//
// HPKE alone does not say who encrypted something, and a public key alone does
// not say whose it is. Somebody who can only write to the database could
// therefore put their own key in place of either. Both values are additionally
// sealed with the server key, which does not live in the database.

func suite() (hpke.KEM, hpke.KDF, hpke.AEAD) {
	return hpke.MLKEM768X25519(), hpke.HKDFSHA256(), hpke.AES256GCM()
}

// NewKeyPair returns the private key wrapped by dek and the public key sealed
// with the server key, both bound to the user.
func (k *Keyring) NewKeyPair(userID string, dek []byte) (private, public []byte, err error) {
	kem, _, _ := suite()
	key, err := kem.GenerateKey()
	if err != nil {
		return nil, nil, err
	}
	raw, err := key.Bytes()
	if err != nil {
		return nil, nil, err
	}
	if private, err = Seal(dek, raw, "private-key:"+userID); err != nil {
		return nil, nil, err
	}
	public, err = Seal(k.ServerKey("public-key"), key.PublicKey().Bytes(), "public-key:"+userID)
	return private, public, err
}

// ShareKey encrypts key to the user who owns the sealed public key.
func (k *Keyring) ShareKey(userID string, public, key []byte, context string) ([]byte, error) {
	kem, kdf, aead := suite()
	raw, err := Open(k.ServerKey("public-key"), public, "public-key:"+userID)
	if err != nil {
		return nil, err
	}
	pk, err := kem.NewPublicKey(raw)
	if err != nil {
		return nil, err
	}
	context = "share:" + context + ":" + userID
	ct, err := hpke.Seal(pk, kdf, aead, []byte(context), key)
	if err != nil {
		return nil, err
	}
	return Seal(k.ServerKey("share"), ct, context)
}

// PrivateKey is an opened private key; it lives only as long as the request.
type PrivateKey struct {
	user string
	key  hpke.PrivateKey
}

func OpenPrivateKey(userID string, dek, sealed []byte) (*PrivateKey, error) {
	raw, err := Open(dek, sealed, "private-key:"+userID)
	if err != nil {
		return nil, err
	}
	kem, _, _ := suite()
	key, err := kem.NewPrivateKey(raw)
	if err != nil {
		return nil, errors.New("vault: malformed private key")
	}
	return &PrivateKey{userID, key}, nil
}

// OpenShare returns a key that ShareKey encrypted to this user.
func (k *Keyring) OpenShare(p *PrivateKey, sealed []byte, context string) ([]byte, error) {
	_, kdf, aead := suite()
	context = "share:" + context + ":" + p.user
	ct, err := Open(k.ServerKey("share"), sealed, context)
	if err != nil {
		return nil, err
	}
	key, err := hpke.Open(p.key, kdf, aead, []byte(context), ct)
	if err != nil {
		return nil, ErrDecrypt
	}
	return key, nil
}
