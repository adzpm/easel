package core

import (
	_ "embed"
	"strings"
)

// The require blocks and go.sum of an exported project, made by
// `go run ./cmd/exportdeps` from a module that imports every package the
// generator can emit. TestExportDepsMatchCore checks that the core renders
// with exactly these versions.
var (
	//go:embed exportdeps/require.txt
	goRequire string
	//go:embed exportdeps/go.sum.txt
	goSum string
)

// ExportGoVersion is the go directive of exported projects.
const ExportGoVersion = "1.26.0"

func goMod(module string) string {
	return "module " + module + "\n\ngo " + ExportGoVersion + "\n\n" + strings.TrimSpace(goRequire) + "\n"
}
