package vault

import (
	"bytes"
	"testing"
)

func TestShareKey(t *testing.T) {
	k, _ := NewKeyring(Random(32))
	other, _ := NewKeyring(Random(32))
	dek, secret := Random(32), Random(32)
	priv, pub, err := k.NewKeyPair("ben", dek)
	if err != nil {
		t.Fatal(err)
	}
	ben, err := OpenPrivateKey("ben", dek, priv)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := k.ShareKey("ben", pub, secret, "space-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := k.OpenShare(ben, sealed, "space-1"); err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("own share does not open: %v", err)
	}
	if _, err := k.OpenShare(ben, sealed, "space-2"); err == nil {
		t.Error("share opens for another space")
	}
	if _, err := other.OpenShare(ben, sealed, "space-1"); err == nil {
		t.Error("share opens without the server key")
	}
	if _, err := OpenPrivateKey("ben", Random(32), priv); err == nil {
		t.Error("private key opens with a foreign data key")
	}
	if _, err := OpenPrivateKey("eve", dek, priv); err == nil {
		t.Error("private key opens for another user")
	}
	// eve's own key pair must not be usable in ben's place, nor open ben's share
	evePriv, evePub, _ := k.NewKeyPair("eve", dek)
	if _, err := k.ShareKey("ben", evePub, secret, "space-1"); err == nil {
		t.Error("a swapped public key is accepted")
	}
	eve, _ := OpenPrivateKey("eve", dek, evePriv)
	if _, err := k.OpenShare(eve, sealed, "space-1"); err == nil {
		t.Error("eve opens ben's share")
	}
}
