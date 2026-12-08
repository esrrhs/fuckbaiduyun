package main

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed Icon.png
var iconPNG []byte

func appIcon() fyne.Resource {
	return fyne.NewStaticResource("Icon.png", iconPNG)
}
