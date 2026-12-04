package system

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
)

const ProfileUpdate = "account:profile:update"

type ProfileChanges struct {
	DisplayName string
	Bio         *string
	Links       *[]string
}

func (u Users) UpdateOwnProfile(ctx context.Context, actor auth.Account, requestID string, changes ProfileChanges) (auth.Account, error) {
	var current auth.Account
	start := time.Now()
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Table("sys_user").Select("id", "username", "display_name", "status", "session_version", "bio", "profile_links").
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current, actor.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return auth.ErrSession
		}
		if err != nil {
			return err
		}
		if current.Status != "ENABLED" || current.SessionVersion != actor.SessionVersion {
			return auth.ErrSession
		}
		next := current
		next.DisplayName = changes.DisplayName
		if changes.Bio != nil {
			next.Bio = *changes.Bio
		}
		if changes.Links != nil {
			next.ProfileLinks = *changes.Links
		}
		if current.DisplayName == next.DisplayName && current.Bio == next.Bio && slices.Equal(current.ProfileLinks, next.ProfileLinks) {
			return nil
		}
		links, err := json.Marshal(next.ProfileLinks)
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE sys_user SET display_name = ?, bio = ?, profile_links = CAST(? AS jsonb),
			version = version + 1, updated_at = now() WHERE id = ?`, next.DisplayName, next.Bio, string(links), current.ID).Error; err != nil {
			return err
		}
		current = next
		return auditWrite(tx, requestID, actor.ID, ProfileUpdate, "USER", current.ID, start)
	})
	return current, err
}
