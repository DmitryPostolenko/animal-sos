package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type geocoding interface {
	Search(context.Context, value.ID, value.ID, string, string) ([]contract.Result, error)
	Reverse(context.Context, value.ID, value.ID, contract.Point, string) (*contract.Result, error)
}

type Handler struct {
	Account   identity.ActiveAccount
	Region    func(context.Context, contract.Point, value.ID) (value.ID, error)
	Geocoding geocoding
	Directory query.Directory
}

func (s Handler) requireAccount(c *gin.Context) (value.ID, bool) {
	actor, err := s.Account(c.Request.Context(), identity.Bearer(c.Request.Header.Values("Authorization")))
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return value.ID{}, false
	}
	return actor, true
}

func (s Handler) Register(routes *gin.RouterGroup) {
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

func (s Handler) validate(c *gin.Context) {
	fields, err := requestObject(c, "point", "region_id")
	point, validPoint := requestPoint(fields["point"])
	region, validRegion := requestedRegion(fields, false)
	if err != nil || !validRegion || !validPoint {
		httpapi.Problem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	id, err := s.Region(c.Request.Context(), point, region)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"region_id": id})
}

func (s Handler) search(c *gin.Context) {
	account, ok := s.requireAccount(c)
	if !ok {
		return
	}
	fields, err := requestObject(c, "query", "region_id", "locale")
	region, locale, valid := geocodeInput(fields)
	var query string
	if err != nil || !valid || json.Unmarshal(fields["query"], &query) != nil {
		httpapi.Problem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}

	items, err := s.Geocoding.Search(c.Request.Context(), account, region, query, locale)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s Handler) reverse(c *gin.Context) {
	account, ok := s.requireAccount(c)
	if !ok {
		return
	}
	fields, err := requestObject(c, "point", "region_id", "locale")
	region, locale, valid := geocodeInput(fields)
	point, validPoint := requestPoint(fields["point"])
	if err != nil || !valid || !validPoint {
		httpapi.Problem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	result, err := s.Geocoding.Reverse(c.Request.Context(), account, region, point, locale)
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": result})
}

func requestPoint(raw []byte) (contract.Point, bool) {
	var input httpapi.PointInput
	if json.Unmarshal(raw, &input) != nil {
		return contract.Point{}, false
	}
	point := contract.Point(input)
	return point, point.Valid()
}

func requestObject(c *gin.Context, allowed ...string) (map[string]json.RawMessage, error) {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, contract.ErrInvalidObject
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil || !utf8.Valid(raw) {
		return nil, contract.ErrInvalidObject
	}
	return contract.ObjectFields(raw, allowed...)
}

func writeCoverageError(c *gin.Context, err error) {
	if errors.Is(err, query.ErrInvalid) || errors.Is(err, command.ErrInvalidGeocoding) {
		httpapi.Problem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	if errors.Is(err, command.ErrRateLimited) {
		httpapi.Problem(c, http.StatusTooManyRequests, "RATE_LIMITED", 60)
		return
	}

	if errors.Is(err, contract.ErrOutsideCoverage) {
		httpapi.Problem(c, http.StatusBadRequest, "OUTSIDE_SERVICE_AREA", 0)
		return
	}
	httpapi.Problem(c, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", 0)
}

func requestedRegion(fields map[string]json.RawMessage, required bool) (value.ID, bool) {
	var id value.ID
	raw, supplied := fields["region_id"]
	if !supplied {
		return id, !required
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return id, false
	}
	id = value.ParseID(text)
	return id, id.Valid
}

func geocodeInput(fields map[string]json.RawMessage) (value.ID, string, bool) {
	region, valid := requestedRegion(fields, true)
	var locale string
	valid = valid && json.Unmarshal(fields["locale"], &locale) == nil && contract.ValidLocale(locale)
	return region, locale, valid
}
