package app

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
)

func loadDeviceCodec() ([32]byte, *notifications.DeviceTokenCodec, error) {
	key, err := readIdentityKey("PUSH_DEVICE_KEY")
	if err != nil {
		return [32]byte{}, nil, err
	}
	codec, err := notifications.NewDeviceTokenCodec(key)
	if err != nil {
		return [32]byte{}, nil, errors.New("failed to initialize device token storage")
	}
	return key, codec, nil
}
