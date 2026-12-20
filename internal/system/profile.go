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
	ErrProfileIcon        = errors.New("invalid personal link icon")
	ErrProfileLocation    = errors.New("profile location is not enabled")
	ErrProfileRequired    = errors.New("display name and email are required")
	ErrProfileEmailDomain = errors.New("profile email domain is not enabled")
)

type ProfileChanges struct {
	DisplayName                *string
	Bio                        *string
	LinkIcons                  *[]string
	Links                      *[]string
	Email                      *string
	EmailCode, CurrentPassword string
	Birthday                   *string
	PhoneNumber                *string
	PhoneCode                  string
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
			if next.DisplayName != current.DisplayName {
				if err := checkReservedName(tx, next.DisplayName); err != nil {
					return err
				}
			}
		}
		if changes.Bio != nil {
			next.Bio = *changes.Bio
		}
		if changes.Links != nil {
			next.ProfileLinks = *changes.Links
			if changes.LinkIcons != nil {
				if len(*changes.LinkIcons) != len(next.ProfileLinks) {
					return ErrProfileIcon
				}
				next.ProfileLinkIcons = *changes.LinkIcons
				for _, icon := range next.ProfileLinkIcons {
					if validMenuIcon(icon) {
						continue
					}
					if !validFooterIcon(icon) {
						return ErrProfileIcon
					}
					var owned bool
					if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM site_attachment WHERE public_path=? AND uploader_id=? AND NOT is_avatar AND media_type LIKE 'image/%')", icon, actor.ID).Scan(&owned).Error; err != nil {
						return err
					}
					if !owned {
						return ErrProfileIcon
					}
				}
			} else if !slices.Equal(next.ProfileLinks, current.ProfileLinks) {
				// Legacy clients send only URLs. Keep the icons paired by URL.
				next.ProfileLinkIcons = make([]string, len(next.ProfileLinks))
				for i, link := range next.ProfileLinks {
					if j := slices.Index(current.ProfileLinks, link); j >= 0 && j < len(current.ProfileLinkIcons) {
						next.ProfileLinkIcons[i] = current.ProfileLinkIcons[j]
					}
				}
			}
			if !slices.ContainsFunc(next.ProfileLinkIcons, func(icon string) bool { return icon != "" }) {
				next.ProfileLinkIcons = []string{}
			}
		}
		if strings.TrimSpace(next.DisplayName) == "" || (changes.Email == nil && current.Email == "") || (changes.Email != nil && strings.TrimSpace(*changes.Email) == "") {
			return ErrProfileRequired
		}
		if changes.Email != nil && (*changes.Email != current.Email || !current.EmailVerified) {
			if !current.MatchesPassword(changes.CurrentPassword) {
				return auth.ErrCredentials
			}
			next.Email, err = normalizeEmail(*changes.Email)
			if err != nil {
				return err
			}
			if err = checkDomain(tx, next.Email); err != nil {
				return err
			}
			if u.sender(tx) == nil {
				return ErrMailUnavailable
			}
			if err = u.Codes.Consume(ctx, challenge(Bind, next.Email, current), changes.EmailCode); err != nil {
				return err
			}
			next.EmailVerified = true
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
		if changes.PhoneNumber != nil && (*changes.PhoneNumber != current.PhoneNumber || changes.PhoneCode != "") {
			next.PhoneNumber = *changes.PhoneNumber
			next.VerifiedPhone = ""
			if next.PhoneNumber != "" {
				next.VerifiedPhone, err = u.verifyPhone(ctx, tx, current, next.PhoneNumber, changes.PhoneCode)
				if err != nil {
					return err
				}
			}
			next.PhoneVerified = next.VerifiedPhone != ""
		}
		if current.DisplayName == next.DisplayName && current.Bio == next.Bio && slices.Equal(current.ProfileLinks, next.ProfileLinks) && slices.Equal(current.ProfileLinkIcons, next.ProfileLinkIcons) &&
			current.Email == next.Email && current.EmailVerified == next.EmailVerified && current.Birthday == next.Birthday && current.PhoneNumber == next.PhoneNumber && current.VerifiedPhone == next.VerifiedPhone &&
			current.Location == next.Location {
			return nil
		}
		links, err := json.Marshal(next.ProfileLinks)
		if err != nil {
			return err
		}
		icons, err := json.Marshal(append([]string{}, next.ProfileLinkIcons...))
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE sys_user SET profile_link_icons=CAST(? AS jsonb), display_name = ?, bio = ?, profile_links = CAST(? AS jsonb),
			email = ?, email_verified=?, birthday = NULLIF(?, '')::date, phone_number = ?, verified_phone=?, location = ?,
			version = version + 1, updated_at = now() WHERE id = ?`,
			string(icons), next.DisplayName, next.Bio, string(links), next.Email, next.EmailVerified, next.Birthday, next.PhoneNumber, next.VerifiedPhone, next.Location, current.ID).Error; err != nil {
			return err
		}
		next.Version++
		current = next
		return auditWrite(tx, requestID, actor.ID, ProfileUpdate, "USER", current.ID, start)
	})
	current.PasswordHash = ""
	return current, phoneConflict(emailConflict(err))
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
