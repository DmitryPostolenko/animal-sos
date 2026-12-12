package geo

import (
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/gin-gonic/gin"
)

func (s *Service) listRegions(c *gin.Context) {
	query, valid := listQuery(c, "limit", "cursor")
	limit, after, pageValid := s.readPage(query, "regions/by-id")
	if !valid || !pageValid {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	page, err := s.regions(c.Request.Context(), after, limit)
	if err != nil {
		WriteUnavailable(c)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (s *Service) listContacts(c *gin.Context) {
	query, valid := listQuery(c, "limit", "cursor", "region_id", "category", "capability")
	region, regionValid := parseUUID(query.Get("region_id"))
	category, capability := query.Get("category"), query.Get("capability")
	binding := "contacts/by-id/" + region.String() + "/" + category + "/" + capability
	limit, after, pageValid := s.readPage(query, binding)
	if !valid || !regionValid || !pageValid ||
		(category != "" && !ValidContactCategory(category)) ||
		(capability != "" && !ValidCapability(capability)) {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}

	page, err := s.contacts(c.Request.Context(), region, after, category, capability, binding, limit)
	if errors.Is(err, ErrOutsideCoverage) {
		writeProblem(c, http.StatusNotFound, "NOT_FOUND", 0)
		return
	}
	if err != nil {
		WriteUnavailable(c)
		return
	}
	c.JSON(http.StatusOK, page)
}

func listQuery(c *gin.Context, fields ...string) (url.Values, bool) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, false
	}
	for key, values := range query {
		if !slices.Contains(fields, key) || len(values) != 1 || values[0] == "" {
			return nil, false
		}
	}
	return query, true
}
