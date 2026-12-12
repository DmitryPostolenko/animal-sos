package media

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"regexp"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxUploadBytes int64 = 10 << 20

type Service struct {
	db            *pgxpool.Pool
	auth          func(pgx.Tx) identity.Access
	store         ObjectStore
	key           [32]byte
	writesEnabled bool
}

func New(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, store ObjectStore, key [32]byte, writesEnabled bool) *Service {
	return &Service{db: db, auth: auth, store: store, key: key, writesEnabled: writesEnabled}
}

type command struct {
	ContentType      string
	ByteSize         int64
	Sensitivity      string
	SuspectedCruelty bool
}

type State struct {
	ID              pgtype.UUID `json:"id"`
	ProcessingState string      `json:"processing_state"`
	ModerationState string      `json:"moderation_state"`
	Sensitivity     string      `json:"sensitivity"`
}

type problem struct {
	status int
	code   string
	retry  int
}

func (p *problem) Error() string { return p.code }

var (
	invalid           = &problem{400, "VALIDATION_FAILED", 0}
	missing           = &problem{404, "NOT_FOUND", 0}
	readOnly          = &problem{403, "SERVICE_READ_ONLY", 0}
	expired           = &problem{409, "UPLOAD_EXPIRED", 0}
	quota             = &problem{409, "MEDIA_QUOTA_EXCEEDED", 0}
	reused            = &problem{409, "IDEMPOTENCY_KEY_REUSED", 0}
	unavailableObject = &problem{409, "UPLOAD_INCOMPLETE", 0}
	slowDown          = &problem{429, "RATE_LIMITED", 60}
)

func newID() pgtype.UUID {
	var id pgtype.UUID
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	id.Valid = true
	return id
}

func uploadFailure(err error) *problem {
	var p *problem
	if !errors.As(err, &p) {
		var pgErr *pgconn.PgError
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			p = &problem{status, code, retry}
		} else if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			p = &problem{409, "REQUEST_IN_PROGRESS", 2}
		} else {
			p = &problem{503, "PROVIDER_UNAVAILABLE", 0}
		}
	}
	return p
}

var validKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func (s *Service) digest(domain string, data []byte) []byte {
	m := hmac.New(sha256.New, s.key[:])
	m.Write([]byte(domain))
	m.Write([]byte{0})
	m.Write(data)
	return m.Sum(nil)
}
