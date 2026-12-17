package auth

// Problem codes are fixed and safe to send to the interface. Server messages,
// redirect URLs and partial token responses stay out of error chains.
type Problem string

func (p Problem) Error() string { return string(p) }

const (
	ErrCanceled        Problem = "consent_canceled"
	ErrTimeout         Problem = "sign_in_timeout"
	ErrBrowser         Problem = "browser_unavailable"
	ErrCallback        Problem = "callback_unavailable"
	ErrSignIn          Problem = "authentication_failed"
	ErrRegistration    Problem = "application_rejected"
	ErrSession         Problem = "sign_in_required"
	ErrXboxProfile     Problem = "xbox_profile_missing"
	ErrXboxRegion      Problem = "xbox_region"
	ErrXboxChild       Problem = "xbox_family"
	ErrXboxAge         Problem = "xbox_age"
	ErrXboxRestriction Problem = "xbox_restricted"
	ErrMicrosoftDown   Problem = "microsoft_unavailable"
	ErrXboxDown        Problem = "xbox_unavailable"
	ErrMinecraftDown   Problem = "minecraft_unavailable"
	ErrLicense         Problem = "no_license"
	ErrProfile         Problem = "profile_missing"
	ErrResponse        Problem = "invalid_service_response"
	ErrRejectedToken   Problem = "minecraft_session_rejected"
	ErrAccountMismatch Problem = "wrong_account"
	ErrVault           Problem = "secure_storage_unavailable"
	ErrStorage         Problem = "account_storage_unavailable"
	ErrConflict        Problem = "accounts_changed"
	ErrAccountBusy     Problem = "accounts_busy"
)
