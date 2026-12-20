// Command apisite serves HTML pages and PostgreSQL RPC methods.
package main

import (
	"context"
	"os"

	"github.com/LeKovr/go-kit/config"
	"github.com/apisite/apisite/app"
)

var version = "0.0-dev"

func main() {
	config.SetApplicationVersion("apisite", version)
	os.Exit(app.Run(context.Background(), version, os.Args[1:]))
}
