package main

import (
	"os"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform"
)

func main() {
	os.Exit(platform.Run(platform.MediaWorker))
}
