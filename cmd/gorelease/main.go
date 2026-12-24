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
    gorelease version

Commands:
    %s <tag> <dir>  In a webtyp app, on GitHub Actions (.github/workflows/release.yml from gorelease.AppReleaseWorkflow):
                   build and push the image with GITHUB_TOKEN, write compose.yaml and manifest.txt into <dir>.
                   The workflow signs them keyless; nothing is ever signed on a developer machine.
    version        Print GORELEASE_VERSION and exit

Binaries are released the same way: each repository's .github/workflows/release.yml (gorelease.BinaryRelease)
builds, signs keyless and publishes them on every pushed tag.
`, gorelease.CommandApp, gorelease.CommandApp)
	}

	switch {
	case len(os.Args) == 2 && os.Args[1] == "version":
		fmt.Printf("GORELEASE_VERSION=%s\n", gorelease.Version)
	case len(os.Args) == 4 && os.Args[1] == gorelease.CommandApp:
		if err := buildApp(os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func buildApp(tag, dir string) error {
	git, err := gitmod.NewGit()
	if err != nil {
		return err
	}
	g, err := gorelease.New(git)
	if err != nil {
		return err
	}
	g.SetLog(func(args ...any) { fmt.Println(args...) })
	return g.BuildAppRelease(tag, dir, gorelease.AppDeps{})
}
