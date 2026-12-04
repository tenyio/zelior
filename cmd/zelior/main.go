package main

import (
	"os"

	"zelior/internal/app"
)

var version = "dev"

func main() {
	os.Exit(app.Execute(os.Args[1:], version))
}
