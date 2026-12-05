package ids

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
)

var (
	productIDPattern      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	eventIDPattern        = regexp.MustCompile(`^evt_[A-Za-z0-9-]{8,64}$`)
	anonymousIDPattern    = regexp.MustCompile(`^anon_[A-Za-z0-9-]{8,64}$`)
	interventionIDPattern = regexp.MustCompile(`^int_[a-f0-9]{24}$`)
)

func New(prefix string) string {
	return random(prefix, 12)
}

func NewSecret(prefix string) string {
	return random(prefix, 32)
}

func random(prefix string, size int) string {
	randomBytes := make([]byte, size)
	rand.Read(randomBytes)
	return prefix + hex.EncodeToString(randomBytes)
}

func IsProductID(value string) bool {
	return productIDPattern.MatchString(value)
}

func IsEventID(value string) bool {
	return eventIDPattern.MatchString(value)
}

func IsAnonymousID(value string) bool {
	return anonymousIDPattern.MatchString(value)
}

func IsInterventionID(value string) bool {
	return interventionIDPattern.MatchString(value)
}
