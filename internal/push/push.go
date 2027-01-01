// Package push sends Web Push messages (RFC 8030) with the standard library:
// encrypted for the receiving browser (RFC 8291) and signed by this server
// (VAPID, RFC 8292). The push service of the browser maker sees neither text
// nor user, only that a message of this server went to one of its browsers.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrGone: the browser has withdrawn its permission, the address is dead.
	ErrGone = errors.New("push: subscription is gone")
	// ErrTemporary: worth another try later.
	ErrTemporary = errors.New("push: service not available")
)

var b64 = base64.RawURLEncoding

// Subscription is what a browser hands out: where to send, and its keys.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
	Lang     string `json:"lang"`
}

// services are the push services of Chrome, Firefox, Safari and Edge. Users
// choose the address, so without this list they could make the server call
// any host in its network.
var services = []string{"fcm.googleapis.com", ".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}

func (s Subscription) keys() (ua *ecdh.PublicKey, auth []byte, err error) {
	raw, err := b64.DecodeString(strings.TrimRight(s.P256dh, "="))
	if err != nil {
		return nil, nil, errors.New("push: malformed key")
	}
	if ua, err = ecdh.P256().NewPublicKey(raw); err != nil {
		return nil, nil, errors.New("push: malformed key")
	}
	if auth, err = b64.DecodeString(strings.TrimRight(s.Auth, "=")); err != nil || len(auth) != 16 {
		return nil, nil, errors.New("push: malformed secret")
	}
	return ua, auth, nil
}

func (s Subscription) target() (*url.URL, error) {
	u, err := url.Parse(s.Endpoint)
	if err != nil || len(s.Endpoint) > 2048 || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil, errors.New("push: malformed address")
	}
	for _, h := range services {
		if u.Host == h || h[0] == '.' && strings.HasSuffix(u.Host, h) {
			return u, nil
		}
	}
	return nil, errors.New("push: unknown push service")
}

// Check validates a subscription before it is stored.
func (s Subscription) Check() error {
	if _, err := s.target(); err != nil {
		return err
	}
	_, _, err := s.keys()
	return err
}

type Sender struct {
	key     *ecdsa.PrivateKey
	public  string
	subject string
	HTTP    *http.Client
}

// New derives the signing key from 32 secret bytes, so there is nothing more
// to store. subject is a URL under which push services find the operator.
func New(seed []byte, subject string) (*Sender, error) {
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), seed)
	if err != nil {
		return nil, fmt.Errorf("push: signing key: %w", err)
	}
	pub, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return &Sender{key: key, public: b64.EncodeToString(pub), subject: subject, HTTP: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// PublicKey is what browsers need to subscribe.
func (s *Sender) PublicKey() string { return s.public }

func (s *Sender) token(audience string, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{"aud": audience, "exp": now.Add(12 * time.Hour).Unix(), "sub": s.subject})
	if err != nil {
		return "", err
	}
	msg := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(msg))
	r, v, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	v.FillBytes(sig[32:])
	return msg + "." + b64.EncodeToString(sig), nil
}

// Send delivers one message. The push service keeps it for a day if the
// device is offline; a newer one with the same topic replaces it.
func (s *Sender) Send(ctx context.Context, sub Subscription, topic string, payload []byte) error {
	u, err := sub.target()
	if err != nil {
		return err
	}
	ua, auth, err := sub.keys()
	if err != nil {
		return err
	}
	own, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails
	body, err := encrypt(ua, auth, own, salt, payload)
	if err != nil {
		return err
	}
	jwt, err := s.token("https://"+u.Host, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Topic", topic)
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+s.public)
	res, err := s.HTTP.Do(req)
	if err != nil {
		// Without the cause: it contains the address, which is a secret.
		return ErrTemporary
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return fmt.Errorf("%w: status %d", ErrTemporary, res.StatusCode)
	}
	return fmt.Errorf("push: %s refused the message with status %d", u.Host, res.StatusCode)
}

const recordSize = 4096

// encrypt implements RFC 8291 with a single aes128gcm record (RFC 8188).
func encrypt(ua *ecdh.PublicKey, auth []byte, own *ecdh.PrivateKey, salt, payload []byte) ([]byte, error) {
	if len(payload) > 3000 {
		return nil, errors.New("push: message too long")
	}
	shared, err := own.ECDH(ua)
	if err != nil {
		return nil, err
	}
	pub := own.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(ua.Bytes())+string(pub), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint32(bytes.Clone(salt), recordSize)
	out = append(out, 65) // length of the uncompressed P-256 point that follows
	out = append(out, pub...)
	plain := append(bytes.Clone(payload), 2)     // 2 marks the last record
	return gcm.Seal(out, nonce, plain, nil), nil //nolint:gosec // G407: key and nonce are derived from a fresh key pair and salt
}
