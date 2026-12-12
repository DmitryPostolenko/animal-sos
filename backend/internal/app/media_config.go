package app

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func LocalMediaStoreFromEnv() (*media.LocalStore, error) {
	cfg, err := config.LocalStorage()
	if err != nil {
		return nil, err
	}
	return media.NewLocalStore(cfg.Root, cfg.UploadBase, cfg.SigningKey)
}

func mediaStorage(cfg config.Storage) (media.ObjectStore, error) {
	switch cfg.Mode {
	case "off":
		return nil, nil
	case "local":
		store, err := media.NewLocalStore(cfg.Root, cfg.UploadBase, cfg.SigningKey)
		if err != nil {
			return nil, errors.New("local media storage configuration is invalid")
		}
		return store, nil
	case "r2":
		store, err := media.NewR2Store(cfg.Endpoint, cfg.Bucket, cfg.AccessKey, cfg.Secret)
		if err != nil {
			return nil, errors.New("R2 media storage configuration is invalid")
		}
		return store, nil
	default:
		return nil, errors.New("MEDIA_STORAGE_MODE must be off, local or r2")
	}
}
