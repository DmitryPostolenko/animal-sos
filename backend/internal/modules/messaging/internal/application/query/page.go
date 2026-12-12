package query

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
)

func readPage(ctx context.Context, r Reader, codec Cursor, filter Filter, binding, raw string, limit int) (contract.Page, error) {
	var result contract.Page
	if limit < 1 || limit > 100 {
		return result, contract.ErrInvalidCursor
	}
	beforeScope, afterScope := "case-messages/before/"+binding, "case-messages/after/"+binding
	if raw != "" {
		scope := beforeScope
		if filter.Forward {
			scope = afterScope
		}
		start, err := codec.Decode(scope, raw)
		if err != nil || (!filter.Forward && !start.ID.Valid) {
			return result, contract.ErrInvalidCursor
		}
		filter.Start = start
	}
	filter.Limit = limit + 1
	rows, err := r.Messages(ctx, filter)
	if err != nil {
		return result, err
	}
	window := application.ReadWindow(len(rows), limit, filter.Forward, raw != "")
	result.Items = append([]contract.Message{}, rows[:window.Count]...)
	if window.KeepCursor {
		result.AfterCursor = raw
		return result, nil
	}
	latest := Position{}
	if window.Count > 0 {
		latest = position(result.Items[window.Latest])
	}
	result.AfterCursor, err = codec.Encode(afterScope, latest)
	if err != nil {
		return contract.Page{}, err
	}
	if window.More {
		if filter.Forward {
			result.NextCursor = &result.AfterCursor
		} else {
			next, err := codec.Encode(beforeScope, position(result.Items[window.Count-1]))
			if err != nil {
				return contract.Page{}, err
			}
			result.NextCursor = &next
		}
	}
	return result, nil
}

func position(row contract.Message) Position { return Position{Time: &row.SentAt, ID: row.ID} }
