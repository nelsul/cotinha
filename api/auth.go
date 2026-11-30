package main

import (
	"crypto/sha256"
	"encoding/hex"
)

// Logging in happens at the account service (accounts.go). Cotinha only hashes the session
// token it gets in the cookie, to cache what the account service answered.
func hashToken(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
