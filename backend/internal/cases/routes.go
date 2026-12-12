package cases

import (
	"crypto/cipher"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	ReportsEnabled  bool
	TermsVersion    string
	PrivacyVersion  string
	UGCRulesVersion string
	CreateKey       [32]byte
}

// Handler shares authenticated reads and signed cursors across case routes.
type Handler struct {
	db     *pgxpool.Pool
	auth   *identity.Service
	cfg    Config
	cursor cipher.AEAD
}

func NewHandler(db *pgxpool.Pool, auth *identity.Service, cfg Config) (*Handler, error) {
	s := &Handler{db: db, auth: auth, cfg: cfg}
	cursor, err := newCaseCursor(s.digest("case-cursor-key-v1", nil))
	if err != nil {
		return nil, err
	}
	s.cursor = cursor
	return s, nil
}

func (s *Handler) RegisterCases(api *gin.RouterGroup) {
	api.GET("/cases", s.listPublic)
	api.GET("/cases/possible-duplicates", s.listPossibleDuplicates)
	api.POST("/cases/:id/follow", s.followCase)
	api.DELETE("/cases/:id/follow", s.unfollowCase)
	api.POST("/cases/:id/observations", s.addObservation)
	api.POST("/cases/:id/claim", s.claimCase)
	api.POST("/cases/:id/release", s.releaseCase)
	api.POST("/cases", s.create)
	api.GET("/cases/:id", s.getDetail)
	api.GET("/cases/:id/events", s.listEvents)
	api.PATCH("/cases/:id", s.update)
	api.GET("/me/cases", s.listMine)
	api.GET("/responder/cases", s.listResponderCases)
	s.registerLifecycle(api)
}
