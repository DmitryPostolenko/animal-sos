package geo

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type activeAccount func(*gin.Context) (pgtype.UUID, bool)

type Service struct {
	db              sqlc.DBTX
	queries         *sqlc.Queries
	account         activeAccount
	cursorKey       [32]byte
	provider        Geocoder
	providerTimeout time.Duration
}

func New(db sqlc.DBTX, account activeAccount, cursorKey [32]byte, provider Geocoder) *Service {
	return &Service{db: db, queries: sqlc.New(db), account: account, cursorKey: cursorKey, provider: provider, providerTimeout: 1500 * time.Millisecond}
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

type Bounds struct {
	West, South, East, North float64
}

type Result struct {
	ProviderRef string   `json:"provider_ref"`
	Label       string   `json:"label"`
	Point       Point    `json:"point"`
	AccuracyM   *float64 `json:"accuracy_m"`
}

// Geocoder returns draft suggestions. Implementations must honor cancellation
// and limit the number of results. The Docker stack leaves it unconfigured.
type Geocoder interface {
	Search(ctx context.Context, query, locale string, bounds Bounds, limit int) ([]Result, error)
	Reverse(ctx context.Context, point Point, locale string) (*Result, error)
}

const geocoderResultLimit = 10

func validResult(result Result) bool {
	return cleanText(result.ProviderRef, 1, 255) && cleanText(result.Label, 1, 300) &&
		result.Point.Valid() && (result.AccuracyM == nil || (*result.AccuracyM >= 0 && *result.AccuracyM <= 40_000_000))
}

func cleanText(input string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(input)
	return utf8.ValidString(input) && length >= minLength && length <= maxLength &&
		!strings.ContainsFunc(input, unicode.IsControl)
}

func (s *Service) validate(c *gin.Context) {
	fields, err := requestObject(c, "point", "region_id")
	var point Point
	region, validRegion := requestedRegion(fields, false)
	if err != nil || !validRegion || json.Unmarshal(fields["point"], &point) != nil {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	id, err := ResolveRegion(c.Request.Context(), s.db, point, region)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"region_id": id})
}

func (s *Service) search(c *gin.Context) {
	account, ok := s.account(c)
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
	if !cleanText(query, 3, 200) {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	ctx := c.Request.Context()
	bounds, err := s.queries.GetEnabledRegionBounds(ctx, region)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrOutsideCoverage
	}
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	if !s.takeGeocodeSlot(c, account) {
		return
	}
	providerCtx, cancel := context.WithTimeout(ctx, s.providerTimeout)
	results, err := s.provider.Search(providerCtx, query, locale, Bounds(bounds), geocoderResultLimit)
	expired := providerCtx.Err() != nil
	cancel()
	if err != nil || expired {
		WriteUnavailable(c)
		return
	}
	items := make([]Result, 0, geocoderResultLimit)
	for _, result := range results[:min(len(results), geocoderResultLimit)] {
		allowed, err := s.regionAllowsResult(ctx, region, result)
		if err != nil {
			WriteUnavailable(c)
			return
		}
		if allowed {
			items = append(items, result)
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Service) reverse(c *gin.Context) {
	account, ok := s.account(c)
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
	ctx := c.Request.Context()
	if _, err := ResolveRegion(ctx, s.db, point, region); err != nil {
		writeCoverageError(c, err)
		return
	}
	if !s.takeGeocodeSlot(c, account) {
		return
	}
	providerCtx, cancel := context.WithTimeout(ctx, s.providerTimeout)
	result, err := s.provider.Reverse(providerCtx, point, locale)
	expired := providerCtx.Err() != nil
	cancel()
	if err != nil || expired {
		WriteUnavailable(c)
		return
	}
	if result != nil {
		allowed, err := s.regionAllowsResult(ctx, region, *result)
		if err != nil {
			WriteUnavailable(c)
			return
		}
		if !allowed {
			result = nil
		}
	}
	c.JSON(http.StatusOK, gin.H{"result": result})
}

func (s *Service) regionAllowsResult(ctx context.Context, region pgtype.UUID, result Result) (bool, error) {
	if !validResult(result) {
		return false, nil
	}
	_, err := ResolveRegion(ctx, s.db, result.Point, region)
	if errors.Is(err, ErrOutsideCoverage) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) takeGeocodeSlot(c *gin.Context, account pgtype.UUID) bool {
	if s.provider == nil {
		WriteUnavailable(c)
		return false
	}
	_, err := s.queries.TakeGeocodingSlot(c.Request.Context(), account)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(c, http.StatusTooManyRequests, "RATE_LIMITED", 60)
		return false
	}
	if err != nil {
		WriteUnavailable(c)
		return false
	}
	return true
}

func requestObject(c *gin.Context, allowed ...string) (map[string]json.RawMessage, error) {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, errInvalidObject
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil || !utf8.Valid(raw) {
		return nil, errInvalidObject
	}
	return objectFields(raw, allowed...)
}

func requestedRegion(fields map[string]json.RawMessage, required bool) (pgtype.UUID, bool) {
	var id pgtype.UUID
	raw, supplied := fields["region_id"]
	if !supplied {
		return id, !required
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return id, false
	}
	return parseUUID(value)
}

func geocodeInput(fields map[string]json.RawMessage) (pgtype.UUID, string, bool) {
	region, valid := requestedRegion(fields, true)
	var locale string
	valid = valid && json.Unmarshal(fields["locale"], &locale) == nil && ValidLocale(locale)
	return region, locale, valid
}

func writeCoverageError(c *gin.Context, err error) {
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
	var id pgtype.UUID
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	id.Valid = true
	var retryAfter *int
	if retry > 0 {
		retryAfter = &retry
		c.Header("Retry-After", strconv.Itoa(retry))
	}
	c.JSON(status, gin.H{"error": gin.H{
		"code": code, "message_key": "errors." + strings.ToLower(code), "request_id": id.String(),
		"field_errors": []any{}, "retry_after_seconds": retryAfter,
	}})
}
