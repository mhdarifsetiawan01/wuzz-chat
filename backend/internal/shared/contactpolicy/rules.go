// Package contactpolicy contains pure contact rules shared by connection status,
// message persistence (P3), and call authorization (P4), without import cycles.
package contactpolicy

// Allows evaluates the recipient rule. Pending follows never count as followers.
// Callers must validate tenant, membership and blocks before using this result.
func Allows(rule string, followsRecipient, mutual bool) bool {
	return rule == "everyone" || rule == "followers" && followsRecipient || rule == "friends" && mutual
}
