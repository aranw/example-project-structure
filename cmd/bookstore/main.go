package main

import (
	"log"
	"os"

	"github.com/urfave/cli/v2"
)

var (
	Name    = "bookstore"
	Version = "dev"
)

func main() {
	app := &cli.App{
		Name:    Name,
		Version: Version,
		Usage:   "Reference HTTP/RPC service demonstrating project layout",
		Commands: []*cli.Command{
			serverCommand(),
		},
	}
	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
