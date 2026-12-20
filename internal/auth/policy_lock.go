package auth

import "gorm.io/gorm"

// Reserve this PostgreSQL advisory-lock namespace for Zelior permission writes.
const (
	policyLockNamespace = 0x5A454C49
	policyLockKey       = 1
)

func LockPolicy(tx *gorm.DB) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(?, ?)", policyLockNamespace, policyLockKey).Error
}

func LockPolicyShared(tx *gorm.DB) error {
	return tx.Exec("SELECT pg_advisory_xact_lock_shared(?, ?)", policyLockNamespace, policyLockKey).Error
}
