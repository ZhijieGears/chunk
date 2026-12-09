package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/chunk"
	"github.com/ZhijieGears/chunk/data"
)

func main() {
	dir, err := installed()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Load(func(lazy bool) (bench.Units, error) {
		c := gearkit.LoadModes()["eager"]
		if lazy {
			c = gearkit.LoadModes()["lazy"]
		}
		_, units, err := chunk.New(dir, c)
		return units, err
	})
}

func installed() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "gears", "load", "chunk")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := datapack.Install(dir, chunk.Manifest); err != nil {
		return "", err
	}
	m, err := datapack.ParseManifest(chunk.Manifest)
	if err != nil {
		return "", err
	}
	for _, p := range m.Provided {
		csv := filepath.Join("..", "tests", "data", p.Name+".csv")
		if err := build.Run(chunk.Manifest, data.Recipes(), []string{"csv", p.Name, csv, dir}, io.Discard); err != nil {
			return "", fmt.Errorf("the table %s the project provides, from the sample rows %s: %w", p.Name, csv, err)
		}
	}
	return dir, nil
}
