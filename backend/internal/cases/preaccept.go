package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

type responderCasePage[T any] struct {
	Scope string `json:"scope"`
	casePage[T]
}

func (s *service) listResponderCases(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "eligible" && scope != "active") {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		token := params.Get("cursor")
		if scope == "active" {
			return s.participantPage(ctx, q, actor, scope, token, limit)
		}
		cursorScope := "cases/responder/eligible/" + actor.String()
		var before casePagePosition
		if token != "" && (!s.decodeCursor(cursorScope, token, &before) || !before.ID.Valid || !before.UpdatedAt.Valid) {
			return nil, invalidInput
		}
		rows, err := q.ReadEligibleResponderCases(ctx, sqlc.ReadEligibleResponderCasesParams{
			ActorID: actor, BeforeID: before.ID, BeforeTime: before.UpdatedAt, PageSize: int32(limit + 1),
		})
		if err != nil {
			return nil, err
		}
		page := responderCasePage[query.EligibleCase]{Scope: scope, casePage: casePage[query.EligibleCase]{Items: make([]query.EligibleCase, 0, min(len(rows), limit))}}
		if len(rows) > limit {
			last := rows[limit-1]
			next := s.encodeCursor(cursorScope, casePagePosition{ID: last.ID, UpdatedAt: last.UpdatedAt})
			if next == "" {
				return nil, unavailable
			}
			page.NextCursor = &next
			rows = rows[:limit]
		}
		for _, row := range rows {
			page.Items = append(page.Items, query.ProjectEligible(row))
		}
		return page, nil
	})
}
