package auth

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var ErrWeakPassword = errors.New("weak password")

// common contains frequently used passwords; the real protection is the
// minimum length of 12 characters together with the second factor.
var common = map[string]bool{}

func init() {
	for _, p := range strings.Fields(`123456789012 password1234 passwort1234 qwertzuiop12 qwertyuiop12 administrator
		adminadmin12 changeme1234 welcome12345 willkommen12 letmein12345 iloveyou1234 coverstack12
		coverstack123 coverstack2026 coverstack2027 sommer2026!! winter2026!! passwordpassword
		passwortpasswort abcdefghijkl abc123456789 passw0rd1234 p@ssw0rd1234 hallo1234567 geheim123456`) {
		common[p] = true
	}
}

// CheckPasswordPolicy enforces length and rejects trivially guessable values.
func CheckPasswordPolicy(pw, username string) error {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < 12:
		return fmt.Errorf("%w: at least 12 characters required", ErrWeakPassword)
	case n > 256:
		return fmt.Errorf("%w: at most 256 characters", ErrWeakPassword)
	case common[strings.ToLower(pw)]:
		return fmt.Errorf("%w: this password is too common", ErrWeakPassword)
	case username != "" && strings.Contains(strings.ToLower(pw), strings.ToLower(username)):
		return fmt.Errorf("%w: must not contain the username", ErrWeakPassword)
	}
	distinct := map[rune]bool{}
	for _, r := range pw {
		distinct[r] = true
	}
	if len(distinct) < 5 {
		return fmt.Errorf("%w: too few distinct characters", ErrWeakPassword)
	}
	return nil
}
