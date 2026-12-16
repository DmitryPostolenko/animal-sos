package app

import (
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func identityConfig(cfg config.Settings) (identity.Config, error) {
	var mailer identity.CodeMailer
	switch cfg.Mail.Mode {
	case "mailpit":
		mailer = identity.MailpitCodeMailer()
	case "tls":
		mail := cfg.Mail
		var err error
		mailer, err = identity.TLSCodeMailer(mail.Address, mail.From, mail.Username, mail.Password)
		if err != nil {
			return identity.Config{}, err
		}
	case "":
	default:
		return identity.Config{}, errors.New("unsupported mail configuration")
	}
	id := cfg.Access.Identity
	return identity.Config{
		Mailer: mailer, OTPKey: id.OTPKey, ReplayKey: id.ReplayKey, TermsVersion: id.TermsVersion, PrivacyVersion: id.PrivacyVersion,
		IPSendsPerHour: id.IPSendsPerHour, DeviceSendsPerHour: id.DeviceSendsPerHour,
		IPVerificationsPerHour: id.IPVerificationsPerHour, DeviceVerificationsPerHour: id.DeviceVerificationsPerHour,
	}, nil
}
