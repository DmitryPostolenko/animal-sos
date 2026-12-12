package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *service) readRequest(c *gin.Context, requiredAuth bool, read func(context.Context, *sqlc.Queries, pgtype.UUID) (any, error)) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	var actor pgtype.UUID
	if requiredAuth || len(c.Request.Header.Values("Authorization")) > 0 {
		actor, err = s.auth.ActiveAccountInTx(c.Request.WithContext(ctx), q)
		if err != nil {
			writeCaseProblem(c, err)
			return
		}
	}
	result, err := read(ctx, q, actor)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *service) getDetail(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, false, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		return readCaseDetail(ctx, q, id, actor)
	})
}

func (s *service) listMine(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "reported" && scope != "accepted") {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		token := params.Get("cursor")
		if scope == "accepted" {
			return s.acceptedCasePage(ctx, q, actor, token, limit)
		}
		return s.participantPage(ctx, q, actor, scope, token, limit)
	})
}

func (s *service) listEvents(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid || !id.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, false, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		return s.readEvents(ctx, q, id, actor, params.Get("cursor"), limit)
	})
}
