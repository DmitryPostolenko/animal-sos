package geo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo/internal/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) requireAccount(c *gin.Context) (pgtype.UUID, bool) {
	actor, err := s.account(c.Request.Context(), identity.Bearer(c.Request.Header.Values("Authorization")))
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return pgtype.UUID{}, false
	}
	return pgtype.UUID(actor), true
}

func (s *Service) Register(routes *gin.RouterGroup) {
	routes = routes.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.GET("/regions", s.listRegions)
	routes.GET("/regional-contacts", s.listContacts)
	routes.POST("/geo/validate", s.validate)
	routes.POST("/geo/search", s.search)
	routes.POST("/geo/reverse", s.reverse)
}

func (s *Service) validate(c *gin.Context) {
	fields, err := requestObject(c, "point", "region_id")
	var point Point
	region, validRegion := requestedRegion(fields, false)
	if err != nil || !validRegion || json.Unmarshal(fields["point"], &point) != nil {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	id, err := s.resolve(c.Request.Context(), point, region)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"region_id": id})
}

func (s *Service) search(c *gin.Context) {
	account, ok := s.requireAccount(c)
	if !ok {
		return
	}
	fields, err := requestObject(c, "query", "region_id", "locale")
	region, locale, valid := geocodeInput(fields)
	var query string
	if err != nil || !valid || json.Unmarshal(fields["query"], &query) != nil {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	query = strings.TrimSpace(query)
	if !domain.CleanText(query, 3, 200) {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	items, err := s.searchRegion(c.Request.Context(), account, region, query, locale)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Service) reverse(c *gin.Context) {
	account, ok := s.requireAccount(c)
	if !ok {
		return
	}
	fields, err := requestObject(c, "point", "region_id", "locale")
	region, locale, valid := geocodeInput(fields)
	var point Point
	if err != nil || !valid || json.Unmarshal(fields["point"], &point) != nil {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	result, err := s.reverseRegion(c.Request.Context(), account, region, point, locale)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": result})
}

func requestObject(c *gin.Context, allowed ...string) (map[string]json.RawMessage, error) {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, domain.ErrInvalidObject
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil || !utf8.Valid(raw) {
		return nil, domain.ErrInvalidObject
	}
	return domain.ObjectFields(raw, allowed...)
}

func writeCoverageError(c *gin.Context, err error) {
	if errors.Is(err, application.ErrRateLimited) {
		writeProblem(c, http.StatusTooManyRequests, "RATE_LIMITED", 60)
		return
	}

	if errors.Is(err, ErrOutsideCoverage) {
		writeProblem(c, http.StatusBadRequest, "OUTSIDE_SERVICE_AREA", 0)
		return
	}
	WriteUnavailable(c)
}

// WriteUnavailable emits the API error envelope without retaining the cause.
func WriteUnavailable(c *gin.Context) {
	writeProblem(c, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", 0)
}

func writeProblem(c *gin.Context, status int, code string, retry int) {
	httpapi.Problem(c, status, code, retry)
}
