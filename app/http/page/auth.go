package page

import "github.com/leancodebox/GooseForum/app/http/controllers/component"

type ErrorPageProps struct {
	Code        string                  `json:"code"`
	Title       string                  `json:"title"`
	MessageCode component.MessageCode   `json:"messageCode,omitempty"`
	Params      component.MessageParams `json:"params,omitempty"`
}

type AgreementTitles struct {
	Terms   string `json:"terms"`
	Privacy string `json:"privacy"`
}

type LoginPageProps struct {
	AgreementTitles     map[string]AgreementTitles `json:"agreementTitles"`
	RegistrationCaptcha string                     `json:"registrationCaptcha,omitempty"`
	CaptchaSiteKey      string                     `json:"captchaSiteKey,omitempty"`
	InitialMode         string                     `json:"initialMode"`
	RedirectURL         string                     `json:"redirectUrl"`
	OAuthProviders      []OAuthProviderPayload     `json:"oauthProviders"`
	InviteOnly          bool                       `json:"inviteOnly,omitempty"`
	InvitationCode      string                     `json:"invitationCode,omitempty"`
}

type OAuthProviderPayload struct {
	Key         string `json:"key"`
	DisplayName string `json:"displayName"`
	LoginURL    string `json:"loginUrl"`
}

type ResetPasswordPageProps struct {
	Token string `json:"token"`
}
