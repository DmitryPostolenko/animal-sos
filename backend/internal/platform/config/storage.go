package config

import (
	"errors"
	"os"
)

type Storage struct {
	Mode                                string
	Root, UploadBase                    string
	SigningKey                          [32]byte
	Endpoint, Bucket, AccessKey, Secret string
}

func CheckLocalUpload() error {
	if os.Getenv("APP_ENV") != "dev" {
		return errors.New("the local media upload listener requires APP_ENV=dev")
	}
	return nil
}

func LocalStorage() (Storage, error) {
	if err := CheckLocalUpload(); err != nil {
		return Storage{}, err
	}
	key, err := readKey("MEDIA_UPLOAD_SIGNING_KEY")
	if err != nil {
		return Storage{}, err
	}
	return Storage{Mode: "local", Root: os.Getenv("MEDIA_LOCAL_ROOT"), UploadBase: os.Getenv("MEDIA_UPLOAD_BASE"), SigningKey: key}, nil
}

func readStorage(mode string) (Storage, error) {
	switch mode {
	case "local":
		return LocalStorage()
	case "r2":
		access, err := requiredSetting("MEDIA_R2_ACCESS_KEY_ID")
		if err != nil {
			return Storage{}, err
		}
		secret, err := requiredSetting("MEDIA_R2_SECRET_ACCESS_KEY")
		if err != nil {
			return Storage{}, err
		}
		return Storage{Mode: mode, Endpoint: os.Getenv("MEDIA_R2_ENDPOINT"), Bucket: os.Getenv("MEDIA_R2_BUCKET"), AccessKey: access, Secret: secret}, nil
	case "off":
		return Storage{Mode: mode}, nil
	default:
		return Storage{}, errors.New("unknown media storage mode")
	}
}

func (cfg *Settings) mediaSettings(worker bool) error {
	cfg.Storage.Mode = os.Getenv("MEDIA_STORAGE_MODE")
	switch cfg.Storage.Mode {
	case "", "off":
		cfg.Storage.Mode = "off"
	case "local":
		if cfg.Environment != "dev" {
			return errors.New("local media storage requires APP_ENV=dev")
		}
	case "r2":
	default:
		return errors.New("MEDIA_STORAGE_MODE must be off, local or r2")
	}
	if worker && cfg.Storage.Mode == "off" {
		return errors.New("media worker requires a private storage mode")
	}
	return nil
}
