package push

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"
)

func raw(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The example of RFC 8291, section 5.
func TestEncryptRFC8291(t *testing.T) {
	own, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", Auth: "BTBZMqHH6r4Tts7J_aSIgg"}
	ua, auth, err := sub.keys()
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt(ua, auth, own, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"), []byte("When I grow up, I want to be a watermelon"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatalf("got %s", b64.EncodeToString(got))
	}
}

func TestTokenIsSigned(t *testing.T) {
	s, err := New(bytes.Repeat([]byte{7}, 32), "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	jwt, err := s.token("https://fcm.googleapis.com", time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}
	p := strings.Split(jwt, ".")
	sig, sum := raw(t, p[2]), sha256.Sum256([]byte(p[0]+"."+p[1]))
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw(t, s.PublicKey()))
	if err != nil {
		t.Fatal(err)
	}
	if !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("signature does not verify")
	}
	var c map[string]any
	if err := json.Unmarshal(raw(t, p[1]), &c); err != nil || c["aud"] != "https://fcm.googleapis.com" || c["exp"] != float64(1000+12*3600) || c["sub"] != "https://example.com" {
		t.Fatalf("claims %v %v", c, err)
	}
}

// The server must not be talked into calling other hosts.
func TestOnlyPushServices(t *testing.T) {
	for addr, ok := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/x":           true,
		"https://web.push.apple.com/x":                    true,
		"https://updates.push.services.mozilla.com/w/x":   true,
		"https://wns2-par02p.notify.windows.com/w/?token": true,
		"http://fcm.googleapis.com/x":                     false,
		"https://fcm.googleapis.com:8443/x":               false,
		"https://fcm.googleapis.com@10.0.0.1/x":           false,
		"https://fcm.googleapis.com.evil.example/x":       false,
		"https://evilpush.apple.com/x":                    false,
		"https://coverstack-db-rw:5432/":                  false,
		"https://127.0.0.1/":                              false,
		"":                                                false,
	} {
		if _, err := (Subscription{Endpoint: addr}).target(); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
}
