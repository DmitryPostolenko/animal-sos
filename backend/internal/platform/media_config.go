package platform

import (
	"errors"
	"os"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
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
		access, err := readMediaSetting("MEDIA_R2_ACCESS_KEY_ID")
		if err != nil {
			return nil, err
		}
		secret, err := readMediaSetting("MEDIA_R2_SECRET_ACCESS_KEY")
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

func readMediaSetting(name string) (string, error) {
	raw := os.Getenv(name)
	path := os.Getenv(name + "_FILE")
	if raw != "" && path != "" {
		return "", errors.New(name + " must use one source")
	}
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", errors.New(name + " file could not be read")
		}
		raw = string(data)
	}
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New(name + " is required")
	}
	return value, nil
}
