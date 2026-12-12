package main

import (
	"os"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/app"
)

func main() {
	os.Exit(app.RunMediaWorker(os.Args[1:]))
}
