package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/chunk"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "chunk", Version: version, Manifest: chunk.Manifest, Open: chunk.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
