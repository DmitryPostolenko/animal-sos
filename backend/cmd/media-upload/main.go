package main

import (
	"os"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/app"
)

func main() {
	os.Exit(app.RunMediaUpload(os.Args[1:], os.Stderr))
}
