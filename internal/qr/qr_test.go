package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Length of the text → first 8 bytes of SHA-256 over the rendered modules.
var golden = map[int]string{
	5:   "82c198a28870ea93",
	17:  "54b496d90d4bd36f",
	30:  "c889cdc6ba4a187d",
	60:  "729fb49d25715d11",
	100: "983d152443d8b014",
	120: "e6b3b3fed15a8b28",
	150: "09dec87aefba6774",
	180: "2107a6257a23d127",
	220: "196874fd5a88e2f8",
	260: "97cd543e692956d7",
}

func render(m [][]bool) string {
	var b strings.Builder
	for _, row := range m {
		for _, d := range row {
			if d {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// The golden hashes belong to codes that were decoded with an independent
// reader (ZBar) when they were recorded.
func TestEncodeGolden(t *testing.T) {
	for n, want := range golden {
		m, err := Encode(strings.Repeat("Coverstack! ", 30)[:n])
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256([]byte(render(m)))
		if got := hex.EncodeToString(h[:8]); got != want {
			t.Errorf("length %d: %s, want %s", n, got, want)
		}
	}
	if _, err := Encode(strings.Repeat("x", 272)); err == nil {
		t.Error("too long text accepted")
	}
}
