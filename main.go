package main

import (
	"embed"
	"log"

	"uterm/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := app.Start(assets); err != nil {
		log.Fatal(err)
	}
}
