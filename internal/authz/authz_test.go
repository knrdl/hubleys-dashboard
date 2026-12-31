package authz

import (
	"testing"

	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
)

func boolRule(b bool) sysconfig.AccessRule {
	return sysconfig.AccessRule{Bool: b}
}

func listRule(rules ...string) sysconfig.AccessRule {
	return sysconfig.AccessRule{Rules: rules}
}

func testUser() *user.Info {
	return &user.Info{
		UserID:   "alice",
		Username: "Alice Smith",
		Email:    "alice@example.org",
		Groups:   []string{"users", "editors"},
	}
}

func TestIsUserAllowed_ZeroValueDenies(t *testing.T) {
	u := testUser()
	if IsUserAllowed(sysconfig.AccessRule{}, sysconfig.AccessRule{}, u) {
		t.Error("zero-value allow (boolean false) should deny access")
	}
	if !IsUserAllowed(boolRule(true), sysconfig.AccessRule{}, u) {
		t.Error("zero-value deny (boolean false) should not deny access")
	}
}

func TestIsUserAllowed_AllowTrue(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(boolRule(true), sysconfig.AccessRule{}, u) {
		t.Error("allow: true should allow access")
	}
}

func TestIsUserAllowed_AllowFalse(t *testing.T) {
	u := testUser()
	if IsUserAllowed(boolRule(false), sysconfig.AccessRule{}, u) {
		t.Error("allow: false should deny access")
	}
}

func TestIsUserAllowed_DenyTrue(t *testing.T) {
	u := testUser()
	if IsUserAllowed(boolRule(true), boolRule(true), u) {
		t.Error("deny: true should deny access even with allow: true")
	}
}

func TestIsUserAllowed_DenyFalse(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(boolRule(true), boolRule(false), u) {
		t.Error("deny: false should not deny access")
	}
}

func TestIsUserAllowed_AllowListMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("user:alice"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [user:alice] should allow alice")
	}
}

func TestIsUserAllowed_AllowListNoMatch(t *testing.T) {
	u := testUser()
	if IsUserAllowed(listRule("user:bob"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [user:bob] should not allow alice")
	}
}

func TestIsUserAllowed_DenyListMatch(t *testing.T) {
	u := testUser()
	if IsUserAllowed(boolRule(true), listRule("user:alice"), u) {
		t.Error("deny: [user:alice] should deny alice even with allow: true")
	}
}

func TestIsUserAllowed_DenyListNoMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(boolRule(true), listRule("user:bob"), u) {
		t.Error("deny: [user:bob] should not deny alice")
	}
}

func TestIsUserAllowed_UsernameMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("username:Alice Smith"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [username:Alice Smith] should match")
	}
}

func TestIsUserAllowed_EmailMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("email:alice@example.org"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [email:alice@example.org] should match")
	}
}

func TestIsUserAllowed_MailAliasMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("mail:alice@example.org"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [mail:alice@example.org] should match (alias for email)")
	}
}

func TestIsUserAllowed_EmailNoEmail(t *testing.T) {
	u := testUser()
	u.Email = ""
	if IsUserAllowed(listRule("email:alice@example.org"), sysconfig.AccessRule{}, u) {
		t.Error("email rule should not match when user has no email")
	}
}

func TestIsUserAllowed_GroupMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("group:editors"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [group:editors] should match")
	}
}

func TestIsUserAllowed_GroupNoMatch(t *testing.T) {
	u := testUser()
	if IsUserAllowed(listRule("group:admins"), sysconfig.AccessRule{}, u) {
		t.Error("allow: [group:admins] should not match")
	}
}

func TestIsUserAllowed_MultipleRulesAnyMatch(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("user:bob", "group:editors"), sysconfig.AccessRule{}, u) {
		t.Error("any matching rule in allow list should grant access")
	}
}

func TestIsUserAllowed_UnknownRuleType(t *testing.T) {
	u := testUser()
	if IsUserAllowed(listRule("unknown:value"), sysconfig.AccessRule{}, u) {
		t.Error("unknown rule type should not match")
	}
}

func TestIsUserAllowed_MalformedRule(t *testing.T) {
	u := testUser()
	if IsUserAllowed(listRule("no-colon"), sysconfig.AccessRule{}, u) {
		t.Error("malformed rule (no colon) should not match")
	}
}

func TestIsUserAllowed_EmptyCondValue(t *testing.T) {
	u := testUser()
	u.Username = "" // username is optional, often empty

	// Empty condValue should never match, even against empty user fields
	if IsUserAllowed(listRule("user:"), sysconfig.AccessRule{}, u) {
		t.Error("empty user: rule should not match")
	}
	if IsUserAllowed(listRule("username:"), sysconfig.AccessRule{}, u) {
		t.Error("empty username: rule should not match even when user.Username is empty")
	}
	if IsUserAllowed(listRule("email:"), sysconfig.AccessRule{}, u) {
		t.Error("empty email: rule should not match")
	}
	if IsUserAllowed(listRule("group:"), sysconfig.AccessRule{}, u) {
		t.Error("empty group: rule should not match")
	}
}

func TestIsUserAllowed_AllowListAndDenyList(t *testing.T) {
	u := testUser()
	if IsUserAllowed(listRule("group:users"), listRule("user:alice"), u) {
		t.Error("deny list should override allow list")
	}
}

func TestIsUserAllowed_CaseInsensitiveType(t *testing.T) {
	u := testUser()
	if !IsUserAllowed(listRule("USER:alice"), sysconfig.AccessRule{}, u) {
		t.Error("rule type should be case-insensitive")
	}
}

func TestIsUserAllowed_ValueWithColon(t *testing.T) {
	u := testUser()
	u.Email = "alice@example.org:extra"
	if !IsUserAllowed(listRule("email:alice@example.org:extra"), sysconfig.AccessRule{}, u) {
		t.Error("rule value containing colons should match correctly")
	}
}
