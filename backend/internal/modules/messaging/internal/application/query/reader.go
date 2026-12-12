package query

import (
	"context"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Position struct {
	Time *time.Time `json:"sent_at"`
	ID   value.ID   `json:"id"`
}

type Filter struct {
	Case, Assignment         value.ID
	Reporter, Staff, Forward bool
	Start                    Position
	Limit                    int
}

type Reader interface {
	Messages(context.Context, Filter) ([]contract.Message, error)
}

type Store interface {
	application.Access
	Reader
	LockRead(context.Context, value.ID) error
}

type Cursor interface {
	Encode(string, Position) (string, error)
	Decode(string, string) (Position, error)
}

type History struct {
	Work   application.Work[Store]
	Cursor Cursor
}

func (h History) Participant(ctx context.Context, c identity.Credentials, id value.ID, before, after string, limit int) (contract.Page, error) {
	var result contract.Page
	if !id.Valid || before != "" && after != "" {
		return result, contract.ErrInvalidCursor
	}
	err := h.Work(ctx, func(ctx context.Context, r Store) error {
		actor, err := r.Account(ctx, c)
		if err != nil {
			return err
		}
		if err = r.LockRead(ctx, id); err != nil {
			return err
		}
		grant, err := application.Current(ctx, r, id, actor)
		if err != nil {
			return err
		}
		audience := domain.Participant{CaseID: id.String(), ActorID: actor.String(), AssignmentID: grant.AssignmentID.String(), Reporter: grant.Reporter, Revision: grant.Revision}
		filter := Filter{Case: id, Assignment: grant.AssignmentID, Reporter: grant.Reporter, Forward: after != ""}
		if grant.Reporter {
			filter.Assignment = value.ID{}
		}
		token := before
		if filter.Forward {
			token = after
		}
		result, err = readPage(ctx, r, h.Cursor, filter, audience.Binding(), token, limit)
		return err
	})
	if err != nil {
		return contract.Page{}, err
	}
	return result, nil
}

type Staff struct {
	Reader Reader
	Cursor Cursor
}

func (s Staff) Read(ctx context.Context, scope string, id value.ID, after string, limit int) (contract.Page, error) {
	if !id.Valid || scope == "" {
		return contract.Page{}, contract.ErrInvalidCursor
	}
	return readPage(ctx, s.Reader, s.Cursor, Filter{Case: id, Staff: true, Forward: true}, domain.StaffBinding(id.String(), scope), after, limit)
}
