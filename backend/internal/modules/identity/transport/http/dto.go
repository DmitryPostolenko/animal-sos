package transport

import "time"

type sessionResponse struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

type profileResponse struct {
	ID                  string   `json:"id"`
	DisplayName         *string  `json:"display_name"`
	Locale              string   `json:"locale"`
	Status              string   `json:"status"`
	Roles               []string `json:"roles"`
	UsageIntent         *string  `json:"usage_intent"`
	HasResponderProfile bool     `json:"has_responder_profile"`
}
