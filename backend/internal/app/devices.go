package app

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications"
)

func newDeviceCodec(key [32]byte) (*notifications.DeviceTokenCodec, error) {
	codec, err := notifications.NewDeviceTokenCodec(key)
	if err != nil {
		return nil, errors.New("failed to initialize device token storage")
	}
	return codec, nil
}
