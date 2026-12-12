package cases

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/gin-gonic/gin"
)

func (s *Handler) listPublic(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	filter, limit, rawCursor, valid := parsePublicCaseQuery(c.Request.URL.RawQuery)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	// The filter shape determines the ordering. Bind it without binding the page size.
	encodedFilter, err := json.Marshal(filter)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	scope := "case-public-list-v1/" + string(encodedFilter)
	var cursor publicCaseCursor
	if rawCursor != "" && (!s.decodeCursor(scope, rawCursor, &cursor) || !cursor.ID.Valid || !cursor.UpdatedAt.Valid) {
		writeCaseProblem(c, invalidInput)
		return
	}
	if filter.BBox != nil && publicBBoxArea(*filter.BBox) > publicViewportMaxAreaM2 {
		writeCaseProblem(c, zoomInRequired)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	var page casePage[query.PublicCase]
	if filter.BBox != nil || filter.RadiusM != 0 {
		page, err = s.spatialPublicPage(ctx, filter, cursor, scope, limit)
	} else {
		page, err = s.recentPublicPage(ctx, filter, cursor, scope, limit)
	}
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}
