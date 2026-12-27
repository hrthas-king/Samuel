//go:build darwin || windows

package workbench

import "embed"

//go:embed web/*
var webAssets embed.FS
