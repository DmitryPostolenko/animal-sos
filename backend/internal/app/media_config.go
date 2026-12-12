package app

import (
	"errors"
	"os"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform"
)

func LocalMediaStoreFromEnv() (*media.LocalStore, error) {
	key, err := readIdentityKey("MEDIA_UPLOAD_SIGNING_KEY")
	if err != nil {
		return nil, err
	}
	return media.NewLocalStore(os.Getenv("MEDIA_LOCAL_ROOT"), os.Getenv("MEDIA_UPLOAD_BASE"), key)
}

func loadMediaStorage(mode string) (media.ObjectStore, error) {
	switch mode {
	case "off":
		return nil, nil
	case "local":
		store, err := LocalMediaStoreFromEnv()
		if err != nil {
			return nil, errors.New("local media storage configuration is invalid")
		}
		return store, nil
	case "r2":
		access, err := platform.RequiredSetting("MEDIA_R2_ACCESS_KEY_ID")
		if err != nil {
			return nil, err
		}
		secret, err := platform.RequiredSetting("MEDIA_R2_SECRET_ACCESS_KEY")
		if err != nil {
			return nil, err
		}
		store, err := media.NewR2Store(os.Getenv("MEDIA_R2_ENDPOINT"), os.Getenv("MEDIA_R2_BUCKET"), access, secret)
		if err != nil {
			return nil, errors.New("R2 media storage configuration is invalid")
		}
		return store, nil
	default:
		return nil, errors.New("MEDIA_STORAGE_MODE must be off, local or r2")
	}
}
