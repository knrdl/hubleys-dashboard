package authz

import (
	"slices"
	"strings"

	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
)

// IsUserAllowed evaluates allow/deny access rules against a user.
// Returns true if the user is allowed access.
//
// Logic:
//   - deny === true or allow === false → immediately false
//   - allow === true or allow list matches → allowed (unless deny list matches)
//   - deny === false or deny list doesn't match → allowed
//
// Rule list entries are "type:value" strings:
//   - user:userid       — matches user.UserID
//   - username:name     — matches user.Username
//   - email:addr        — matches user.Email
//   - mail:addr         — matches user.Email (alias)
//   - group:name        — matches any of user.Groups
func IsUserAllowed(allow, deny sysconfig.AccessRule, u *user.Info) bool {
	if deny.Rules == nil && deny.Bool {
		return false
	}
	if allow.Rules == nil && !allow.Bool {
		return false
	}

	allowed := (allow.Rules == nil && allow.Bool) || matchesRuleList(allow, u)
	denied := deny.Rules != nil && matchesRuleList(deny, u)

	return allowed && !denied
}

// matchesRuleList checks if any rule in the list matches the user.
// Returns false if the rule is in boolean form (Rules == nil).
func matchesRuleList(rule sysconfig.AccessRule, u *user.Info) bool {
	if rule.Rules == nil {
		return false
	}
	return slices.ContainsFunc(rule.Rules, func(cond string) bool {
		return matchesRule(cond, u)
	})
}

// matchesRule checks a single "type:value" rule against the user.
func matchesRule(cond string, u *user.Info) bool {
	parts := strings.SplitN(cond, ":", 2)
	if len(parts) != 2 {
		return false
	}
	condType := strings.ToLower(parts[0])
	condValue := parts[1]
	if condValue == "" {
		return false
	}

	switch condType {
	case "user":
		return condValue == u.UserID
	case "username":
		return condValue == u.Username
	case "email", "mail":
		return u.Email != "" && condValue == u.Email
	case "group":
		for _, g := range u.Groups {
			if g == condValue {
				return true
			}
		}
		return false
	default:
		return false
	}
}
