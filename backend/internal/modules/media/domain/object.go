package domain

import (
	"regexp"
	"strings"
	"time"
)

const (
	ReadTTL              = time.Minute
	MaxUploadBytes int64 = 10 << 20
)

var objectSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func ValidObjectKey(key string) bool {
	if len(key) == 0 || len(key) > 512 {
		return false
	}
	for _, segment := range strings.Split(key, "/") {
		if !objectSegment.MatchString(segment) {
			return false
		}
	}
	return true
}

func DerivativeLimit(key string) int64 {
	kind, id, ok := strings.Cut(key, "/")
	if !ok || !objectSegment.MatchString(id) || !ValidObjectKey(key) {
		return 0
	}
	switch kind {
	case "preview":
		return PreviewLimit
	case "processed":
		return ProcessedLimit
	}
	return 0
}

func ValidUpload(key, mime string, size int64) bool {
	return ValidObjectKey(key) && strings.HasPrefix(key, "quarantine/") &&
		(mime == "image/jpeg" || mime == "image/png") && size > 0 && size <= MaxUploadBytes
}
