package system

import (
	"crypto/rand"
	"time"
)

type UserActivation struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

type CreatedUser struct {
	User
	Activation UserActivation `json:"activation"`
}

func newUserActivation() UserActivation {
	return UserActivation{Code: rand.Text(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
}
