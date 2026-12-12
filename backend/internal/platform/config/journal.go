package config

import (
	"errors"
	"os"
)

type Journal struct {
	Directory string
	Key       [32]byte
}

func readJournal() (Journal, error) {
	key, err := readKey("DELETION_JOURNAL_KEY")
	if err != nil {
		return Journal{}, err
	}
	return Journal{Directory: os.Getenv("DELETION_JOURNAL_DIR"), Key: key}, nil
}

type Recovery struct {
	DatabaseURL                      string
	Journal                          Journal
	CheckpointFile, CheckpointSHA256 string
}

func LoadRecovery() (Recovery, error) {
	if os.Getenv("DELETION_RECOVERY_MODE") != "true" ||
		os.Getenv("WORKER_DELIVERY_ENABLED") != "false" || os.Getenv("PUSH_MODE") != "off" || os.Getenv("SMTP_MODE") != "off" {
		return Recovery{}, errors.New("journal recovery requires explicit recovery mode and disabled delivery")
	}
	cfg, err := loadBase(Worker)
	if err != nil {
		return Recovery{}, err
	}
	journal, err := readJournal()
	if err != nil {
		return Recovery{}, err
	}
	return Recovery{DatabaseURL: cfg.DatabaseURL, Journal: journal, CheckpointFile: os.Getenv("DELETION_JOURNAL_CHECKPOINT_FILE"), CheckpointSHA256: os.Getenv("DELETION_JOURNAL_CHECKPOINT_SHA256")}, nil
}
