package system

import (
	"gorm.io/gorm"
	"zelior/internal/auth"
)

func lockPolicy(tx *gorm.DB) error       { return auth.LockPolicy(tx) }
func lockPolicyShared(tx *gorm.DB) error { return auth.LockPolicyShared(tx) }
