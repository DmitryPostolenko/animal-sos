package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ConfirmationWork func(context.Context, func(context.Context, identity.VerifyDeletion, contract.Erasure) error) error

type Confirmation struct{ Work ConfirmationWork }

func (s Confirmation) Confirm(ctx context.Context, in identity.Erasure, id value.ID, code string) (Receipt, error) {
	var out Receipt
	err := s.Work(ctx, func(ctx context.Context, verify identity.VerifyDeletion, erase contract.Erasure) error {
		account, err := verify(ctx, in, id, code)
		if err != nil {
			return err
		}
		out, err = erase.StartAccount(ctx, account)
		return err
	})
	if err != nil {
		return Receipt{}, err
	}
	return out, nil
}
