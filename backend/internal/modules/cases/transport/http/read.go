package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func respond(c *gin.Context, result any, err error) {
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if result == nil {
		writeCaseProblem(c, contract.ErrUnavailable)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s Reader) listPublic(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	filter, limit, token, valid := parsePublicCaseQuery(c.Request.URL.RawQuery)
	if !valid {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	page, err := s.Search(c.Request.Context(), filter, limit, token)
	respond(c, presentPage(page, presentPublic), err)
}

func (s Reader) listPossibleDuplicates(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	filter, limit, token, _ := parseDuplicateSearch(c.Request.URL.RawQuery)
	// Invalid input is rejected after checking supplied credentials.
	page, err := s.Cases.Duplicates(c.Request.Context(), credentials(c), filter, limit, token)
	respond(c, presentPage(page, presentPublic), err)
}

func (s Reader) getDetail(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	result, err := s.Cases.Detail(c.Request.Context(), credentials(c), id)
	respond(c, presentDetail(result), err)
}

func (s Reader) listMine(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "reported" && scope != "accepted") {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	result, err := s.Cases.List(c.Request.Context(), credentials(c), scope, params.Get("cursor"), limit)
	respond(c, presentScoped(result), err)
}

func (s Reader) listEvents(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid || !id.Valid {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	result, err := s.Cases.Events(c.Request.Context(), credentials(c), id, params.Get("cursor"), limit)
	respond(c, presentTimeline(result), err)
}

func (s Reader) listResponderCases(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "eligible" && scope != "active") {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	result, err := s.Cases.List(c.Request.Context(), credentials(c), scope, params.Get("cursor"), limit)
	respond(c, presentScoped(result), err)
}
