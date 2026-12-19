package auth

import (
	"testing"

	"coverstack/internal/config"
)

func TestAccess(t *testing.T) {
	groups := config.OIDC{AllowedGroups: []string{"family"}, AdminGroups: []string{"it"}}
	for _, c := range []struct {
		name                  string
		cfg                   config.OIDC
		groups                []string
		signIn, create, admin bool
	}{
		{"nothing configured: linked accounts only", config.OIDC{}, []string{"x"}, true, false, false},
		{"everyone", config.OIDC{AllowedGroups: []string{"*"}}, nil, true, true, false},
		{"member", groups, []string{"family"}, true, true, false},
		{"admin", groups, []string{"it"}, true, true, true},
		{"stranger", groups, []string{"guests"}, false, false, false},
		{"group as a path", groups, []string{"/family"}, true, true, false},
		{"path in the settings", config.OIDC{AllowedGroups: []string{"/family"}}, []string{"family"}, true, true, false},
		{"a subgroup is another group", groups, []string{"/guests/family", "/family/guests"}, false, false, false},
		{"no groups at all", groups, nil, false, false, false},
		{"a path to * is not a wildcard", groups, []string{"/*"}, false, false, false},
		{"a group called * is not a wildcard for its members", groups, []string{"*"}, false, false, false},
	} {
		s, cr, a := Access(c.cfg, c.groups)
		if s != c.signIn || cr != c.create || a != c.admin {
			t.Errorf("%s: got %v %v %v", c.name, s, cr, a)
		}
	}
}
