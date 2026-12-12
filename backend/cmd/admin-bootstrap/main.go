package main

import (
	"os"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/app"
)

func main() {
	os.Exit(app.RunAdminBootstrap(os.Args[1:], os.Stdout, os.Stderr))
}
