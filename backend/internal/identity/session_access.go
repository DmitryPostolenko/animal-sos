package identity

import (
	"context"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	localePattern     = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)
	uuidPattern       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	codePattern       = regexp.MustCompile(`^[0-9]{6}$`)
	tokenPattern      = regexp.MustCompile(`^[A-Za-z0-9_-]{43,256}$`)
	attemptKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
)

// ActiveAccountInTx holds the current account lock through the caller's work.
func (s *Service) ActiveAccountInTx(ctx context.Context, credentials Credentials, queries *sqlc.Queries) (pgtype.UUID, error) {
	accountID, _, err := s.ActiveSessionInTx(ctx, credentials, queries)
	return accountID, err
}

// ActiveSessionInTx authenticates the bearer and returns the current session family.
func (s *Service) ActiveSessionInTx(ctx context.Context, credentials Credentials, q *sqlc.Queries) (pgtype.UUID, pgtype.UUID, error) {
	token := credentials.token
	if token == "" {
		return pgtype.UUID{}, pgtype.UUID{}, errAuthRequired
	}
	return activeAccess(ctx, q, token)
}

// ActiveInstallationInTx authenticates the session and its current bound installation.
func (s *Service) ActiveInstallationInTx(ctx context.Context, credentials Credentials, q *sqlc.Queries) (accountID, familyID, deviceID pgtype.UUID, err error) {
	accountID, familyID, err = s.ActiveSessionInTx(ctx, credentials, q)
	if err == nil {
		deviceID, err = q.ReadActiveInstallation(ctx, sqlc.ReadActiveInstallationParams{
			FamilyID: familyID, AccountID: accountID,
		})
		if isMissing(err) {
			err = nil
		}
	}
	return accountID, familyID, deviceID, err
}

// Credentials preserves the distinction between anonymous and malformed
// access. Only a single well-formed bearer can authenticate a session.
type Credentials struct {
	supplied bool
	token    string
}

func (c Credentials) Supplied() bool { return c.supplied }

func allowedField(field string, allowed []string) bool {
	for _, name := range allowed {
		if field == name {
			return true
		}
	}
	return false
}

func NormalizeEmail(input string) (string, bool) {
	if strings.ContainsFunc(input, unicode.IsControl) {
		return "", false
	}
	value := strings.ToLower(strings.TrimSpace(input))
	if len(value) == 0 || len(value) > 254 || strings.ContainsFunc(value, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", false
	}
	address, err := mail.ParseAddress(value)
	return value, err == nil && address.Address == value
}

func validLocale(value string) bool { return len(value) <= 35 && localePattern.MatchString(value) }

func validVersion(value string) bool {
	return value != "" && utf8.RuneCountInString(value) <= 80
}

func parseUUID(value string) pgtype.UUID {
	var id pgtype.UUID
	if uuidPattern.MatchString(value) {
		_ = id.Scan(value)
	}
	return id
}

func optionalUUIDHeader(values []string) (pgtype.UUID, bool) {
	switch len(values) {
	case 0:
		return pgtype.UUID{}, true
	case 1:
		id := parseUUID(values[0])
		return id, id.Valid
	default:
		return pgtype.UUID{}, false
	}
}

func (s *Service) acceptPolicy(ctx context.Context, credentials Credentials, terms, privacy string) error {
	return s.transact(ctx, func(q *sqlc.Queries) error {
		account, err := s.ActiveAccountInTx(ctx, credentials, q)
		if err != nil {
			return err
		}
		if terms != s.cfg.TermsVersion || privacy != s.cfg.PrivacyVersion {
			return errDocumentsStale
		}
		return q.RecordIdentityDocuments(ctx, sqlc.RecordIdentityDocumentsParams{
			AccountID: account, TermsVersion: terms, PrivacyVersion: privacy, AcceptedAt: now(),
		})
	})
}

func (s *Service) authenticate(ctx context.Context, token string) (pgtype.UUID, error) {
	var account pgtype.UUID
	err := s.transact(ctx, func(q *sqlc.Queries) error {
		var err error
		account, _, err = activeAccess(ctx, q, token)
		return err
	})
	return account, err
}
