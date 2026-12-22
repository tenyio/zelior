package settings

// Field names stay stable across settings API versions.
const (
	RegistrationOpen     = "sys.user.register.open"
	ReservedNames        = "sys.user.register.reserved"
	RegisterEnabled      = "sys.user.register.enabled"
	RegisterRole         = "sys.user.register.role"
	CodeTTL              = "sys.email.code.ttl"
	CodeInterval         = "sys.email.code.interval"
	SMSRecoverEnabled    = "sys.user.recover.sms.enabled"
	SMSLoginEnabled      = "sys.user.login.sms.enabled"
	SMSRegisterEnabled   = "sys.user.register.sms.enabled"
	UIAppNameKey         = "ui.app_name"
	UIDefaultPageSizeKey = "ui.default_page_size"
	HomeThemeKey         = "ui.home_theme"
	UIThemeKey           = "ui.console_theme"
)

const (
	Basic        = "basic"
	Verification = "email_verification"
)

func Section(key string) string {
	switch key {
	case UIAppNameKey, UIDefaultPageSizeKey:
		return Basic
	case CodeTTL, CodeInterval:
		return Verification
	case RegistrationOpen, ReservedNames, RegisterEnabled, RegisterRole, SMSRegisterEnabled, SMSLoginEnabled, SMSRecoverEnabled:
		return "registration"
	}
	return ""
}

// Reserved keys have a single owner, even when no theme has been saved.
func Reserved(key string) bool {
	return Section(key) != "" || key == HomeThemeKey || key == UIThemeKey
}
