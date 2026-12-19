package system

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
)

const (
	ProfileUpdate                = "account:profile:update"
	ProfileLocationDictionary    = "sys_user_location"
	ProfileEmailDomainDictionary = "sys_email_domain"
	overseasLocationCode         = "99"
)

var (
	ErrProfileLocation    = errors.New("profile location is not enabled")
	ErrProfileEmailDomain = errors.New("profile email domain is not enabled")
)

type ProfileChanges struct {
	DisplayName                *string
	Bio                        *string
	Links                      *[]string
	Email                      *string
	EmailCode, CurrentPassword string
	Birthday                   *string
	PhoneNumber                *string
	Location                   *string
}

func (u Users) UpdateOwnProfile(ctx context.Context, actor auth.Account, requestID string, changes ProfileChanges) (auth.Account, error) {
	var current auth.Account
	start := time.Now()
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Table("sys_user").Select(auth.AccountProfileColumns+", password_hash").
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
		if changes.DisplayName != nil {
			next.DisplayName = *changes.DisplayName
		}
		if changes.Bio != nil {
			next.Bio = *changes.Bio
		}
		if changes.Links != nil {
			next.ProfileLinks = *changes.Links
		}
		if changes.Email != nil && (*changes.Email != current.Email || *changes.Email != "" && !current.EmailVerified) {
			if !current.MatchesPassword(changes.CurrentPassword) {
				return auth.ErrCredentials
			}
			next.EmailVerified = false
			next.Email = *changes.Email
			if next.Email != "" {
				next.Email, err = normalizeEmail(next.Email)
				if err != nil {
					return err
				}
				if err = checkDomain(tx, next.Email); err != nil {
					return err
				}
				if u.Mail == nil {
					return ErrMailUnavailable
				}
				if err = u.Codes.Consume(ctx, challenge(Bind, next.Email, current), changes.EmailCode); err != nil {
					return err
				}
				next.EmailVerified = true
			}
		}
		if changes.Location != nil && *changes.Location != current.Location {
			next.Location = *changes.Location
			if next.Location != "" {
				if err := requireProfileLocation(tx, next.Location); err != nil {
					return err
				}
			}
		}
		if changes.Birthday != nil {
			next.Birthday = *changes.Birthday
		}
		if changes.PhoneNumber != nil {
			next.PhoneNumber = *changes.PhoneNumber
		}
		if current.DisplayName == next.DisplayName && current.Bio == next.Bio && slices.Equal(current.ProfileLinks, next.ProfileLinks) &&
			current.Email == next.Email && current.EmailVerified == next.EmailVerified && current.Birthday == next.Birthday && current.PhoneNumber == next.PhoneNumber &&
			current.Location == next.Location {
			return nil
		}
		links, err := json.Marshal(next.ProfileLinks)
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE sys_user SET display_name = ?, bio = ?, profile_links = CAST(? AS jsonb),
			email = ?, email_verified=?, birthday = NULLIF(?, '')::date, phone_number = ?, location = ?,
			version = version + 1, updated_at = now() WHERE id = ?`,
			next.DisplayName, next.Bio, string(links), next.Email, next.EmailVerified, next.Birthday, next.PhoneNumber, next.Location, current.ID).Error; err != nil {
			return err
		}
		next.Version++
		current = next
		return auditWrite(tx, requestID, actor.ID, ProfileUpdate, "USER", current.ID, start)
	})
	current.PasswordHash = ""
	return current, emailConflict(err)
}

func requireProfileLocation(tx *gorm.DB, value string) error {
	if value == overseasLocationCode {
		return requireProfileOption(tx, ProfileLocationDictionary, value, ErrProfileLocation)
	}
	// Each saved path names an enabled province, city and county in the same dictionary.
	parts := strings.Split(value, "/")
	if len(parts) != 3 || parts[1] == "" || parts[2] == "" {
		return ErrProfileLocation
	}
	province := parts[0]
	if len(province) != 2 || province[0] < '0' || province[0] > '9' ||
		province[1] < '0' || province[1] > '9' || province == overseasLocationCode {
		return ErrProfileLocation
	}
	ancestors := []string{province, strings.Join(parts[:2], "/"), value}
	var matched int
	err := tx.Raw(`SELECT count(*) FROM sys_dict_item i JOIN sys_dict_type d ON d.id = i.type_id
		WHERE d.code = ? AND d.status = 'ENABLED' AND i.status = 'ENABLED' AND i.value IN ?`,
		ProfileLocationDictionary, ancestors).Scan(&matched).Error
	if err != nil {
		return err
	}
	if matched != len(ancestors) {
		return ErrProfileLocation
	}
	return nil
}

func requireProfileOption(tx *gorm.DB, code, value string, invalid error) error {
	// Use PostgreSQL for writes so an outdated Redis entry cannot accept a choice.
	var enabled bool
	err := tx.Raw(`SELECT EXISTS (
		SELECT 1 FROM sys_dict_item i JOIN sys_dict_type d ON d.id = i.type_id
		WHERE d.code = ? AND i.status = 'ENABLED' AND d.status = 'ENABLED'
			AND (i.value = ? OR (d.code = ? AND lower(i.value) = ?))
	)`, code, value, ProfileEmailDomainDictionary, value).Scan(&enabled).Error
	if err != nil {
		return err
	}
	if !enabled {
		return invalid
	}
	return nil
}
