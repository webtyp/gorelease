package main

import (
	"fmt"
	"os"

	gitmod "webtyp.com/git"
	"webtyp.com/gorelease"
)

// Version is set by the release workflow (-X main.Version=<tag>).
var Version string

func main() {
	if Version != "" {
		gorelease.Version = Version
	}
	usage := func() {
		fmt.Fprintf(os.Stderr, `gorelease - build a webtyp app's release inside its release workflow

Usage:
    gorelease %s <tag> <dir>
    gorelease %s <tag> <dir>
    gorelease version

Commands:
    %s <tag> <dir>  In a webtyp app, on GitHub Actions (.github/workflows/release.yml from gorelease.AppReleaseWorkflow):
                   build and push the image with GITHUB_TOKEN, write compose.yaml and manifest.txt into <dir>.
                   The workflow signs them keyless.
    %s <tag> <dir>  In a webtyp app, on the computer that publishes it: build the image, write it and compose.yaml
                   into <dir>. Nothing is pushed or signed.
    version        Print GORELEASE_VERSION and exit

Binaries are released the same way: each repository's .github/workflows/release.yml (gorelease.BinaryRelease)
builds, signs keyless and publishes them on every pushed tag.
`, gorelease.CommandApp, gorelease.CommandAppImage, gorelease.CommandApp, gorelease.CommandAppImage)
	}

	switch {
	case len(os.Args) == 2 && os.Args[1] == "version":
		fmt.Printf("GORELEASE_VERSION=%s\n", gorelease.Version)
	case len(os.Args) == 4 && os.Args[1] == gorelease.CommandApp:
		buildApp((*gorelease.Gorelease).BuildAppRelease)
	case len(os.Args) == 4 && os.Args[1] == gorelease.CommandAppImage:
		buildApp((*gorelease.Gorelease).BuildAppImage)
	default:
		usage()
		os.Exit(2)
	}
}

// buildApp runs build with the <tag> and <dir> of the command line.
func buildApp(build func(g *gorelease.Gorelease, tag, dir string, deps gorelease.AppDeps) error) {
	git, err := gitmod.NewGit()
	if err == nil {
		var g *gorelease.Gorelease
		if g, err = gorelease.New(git); err == nil {
			g.SetLog(func(args ...any) { fmt.Println(args...) })
			err = build(g, os.Args[2], os.Args[3], gorelease.AppDeps{})
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
