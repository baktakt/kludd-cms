// Package id generates Contentful-style resource identifiers.
package id

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// New returns a 22-character hex identifier (11 random bytes).
func New() (string, error) {
	var b [11]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// MustNew returns a new identifier or panics if the system CSPRNG fails.
func MustNew() string {
	s, err := New()
	if err != nil {
		panic(err)
	}
	return s
}
