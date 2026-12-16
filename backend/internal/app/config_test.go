package app

import (
	"os"
	"path/filepath"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func loadCodeMailer(environment string) (identity.CodeMailer, error) {
	mail, err := config.ReadMail(environment)
	if err != nil {
		return identity.CodeMailer{}, err
	}
	cfg, err := identityConfig(config.Settings{Mail: mail})
	return cfg.Mailer, err
}

func TestSMTPConfiguration(t *testing.T) {
	t.Setenv("SMTP_MODE", "tls")
	t.Setenv("SMTP_ADDR", "smtp.example.invalid:465")
	t.Setenv("SMTP_FROM", "animal@example.invalid")
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD_FILE", "")
	if _, err := loadCodeMailer("prod"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_USERNAME", "operator")
	if _, err := loadCodeMailer("prod"); err == nil {
		t.Fatal("incomplete credentials accepted")
	}
	path := filepath.Join(t.TempDir(), "smtp-password")
	if err := os.WriteFile(path, []byte("DEMO fixture value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_PASSWORD_FILE", path)
	if _, err := loadCodeMailer("prod"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_FROM", "demo@example.invalid\nBcc: unsafe@example.invalid")
	if _, err := loadCodeMailer("prod"); err == nil {
		t.Fatal("invalid sender accepted")
	}
}
