package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var versionFile string
var buildVersion = strings.TrimSpace(versionFile)
