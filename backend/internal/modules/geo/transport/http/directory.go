package transport

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func (s Handler) listRegions(c *gin.Context) {
	params, limit, ok := listQuery(c, "limit", "cursor")
	if !ok {
		httpapi.Problem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	page, err := s.Directory.Regions(c.Request.Context(), limit, params.Get("cursor"))
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, projectPage(page, projectRegion))
}

func (s Handler) listContacts(c *gin.Context) {
	params, limit, ok := listQuery(c, "limit", "cursor", "region_id", "category", "capability")
	if !ok {
		httpapi.Problem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	page, err := s.Directory.Contacts(c.Request.Context(), value.ParseID(params.Get("region_id")), params.Get("category"), params.Get("capability"), limit, params.Get("cursor"))
	if errors.Is(err, contract.ErrOutsideCoverage) {
		httpapi.Problem(c, http.StatusNotFound, "NOT_FOUND", 0)
		return
	}
	if err != nil {
		writeCoverageError(c, err)
		return
	}
	c.JSON(http.StatusOK, projectPage(page, projectContact))
}

func listQuery(c *gin.Context, fields ...string) (url.Values, int, bool) {
	params, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, 0, false
	}
	for key, values := range params {
		if !slices.Contains(fields, key) || len(values) != 1 || values[0] == "" {
			return nil, 0, false
		}
	}
	limit := 30
	if text := params.Get("limit"); text != "" {
		limit, err = strconv.Atoi(text)
		if err != nil {
			return nil, 0, false
		}
	}
	return params, limit, true
}
