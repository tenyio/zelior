package settings

// The former scalar parameter names remain stable for the compatibility API.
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

func AdminOnly(key string) bool {
	section := Section(key)
	return section != "" && section != Basic
}
