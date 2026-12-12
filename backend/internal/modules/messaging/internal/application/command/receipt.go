package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (s Send) persist(ctx context.Context, r Store, actor value.ID, key string, in Input) (contract.Message, error) {
	var empty contract.Message
	payload, err := json.Marshal(in)
	if err != nil {
		return empty, err
	}
	digest := s.digest("case-message-command-v1", payload)
	keyDigest := s.digest("case-message-http-key-v1", []byte(key))
	replay, err := r.Request(ctx, actor, keyDigest)
	if err != nil {
		return empty, err
	}
	if replay != nil && (replay.Case != in.CaseID || !hmac.Equal(replay.Digest, digest)) {
		return empty, ErrKey
	}
	msg, err := r.Existing(ctx, in.CaseID, actor, in.ClientMessageID)
	if err != nil {
		return empty, err
	}
	var result contract.Message
	if msg != nil {
		if !msg.Visible {
			return empty, application.ErrMissing
		}
		if !hmac.Equal(msg.Digest, digest) {
			return empty, ErrClientID
		}
		if replay != nil && replay.Message != msg.Message.ID {
			return empty, ErrReceipt
		}
		result = msg.Message
	} else {
		if replay != nil {
			return empty, ErrReceipt
		}
		if !s.Enabled {
			return empty, ErrReadOnly
		}
		left, limited, err := r.Rate(ctx, actor, messageSendWindow, messageSendLimit-1)
		if err != nil {
			return empty, err
		}
		if limited {
			return empty, RateLimit{Retry: max(1, int((left+time.Second-1)/time.Second))}
		}
		var event value.ID
		result, event, err = r.Insert(ctx, actor, in, digest)
		if err != nil {
			return empty, err
		}
		if err = r.Enqueue(ctx, event, result.SentAt); err != nil {
			return empty, err
		}
	}
	if replay == nil {
		err = r.Record(ctx, actor, keyDigest, Receipt{Case: in.CaseID, Message: result.ID, Digest: digest})
	}
	return result, err
}
