package gorelease

import (
	"errors"
	"fmt"

	"webtyp.com/command"
)

// Version is injected at build time via -ldflags="-X main.Version=..." in cmd/gorelease and copied here.
// It is also used by `gorelease version` output.
var Version = "v0.0.0"

// ErrBinaryReleaseIsCI: binaries are never released from a developer machine (audit D18): only the release
// workflow (BinaryRelease) can sign them keyless, and an unsigned release is refused by every webtyp updater.
var ErrBinaryReleaseIsCI = errors.New("gorelease: binaries are released by .github/workflows/release.yml (gorelease.BinaryRelease) on every pushed tag; an app's release.yml (gorelease.AppReleaseWorkflow) builds its image")

// GitClient is the minimal git interface gorelease needs.
type GitClient interface {
	GetLatestTag() (string, error)
}

// Gorelease builds a webtyp app's release in its release workflow (BuildAppRelease, BuildImage).
type Gorelease struct {
	rootDir       string
	git           GitClient
	log           func(...any)
	consoleOutput func(string)
}

// New creates a new Gorelease handler.
func New(git GitClient) (*Gorelease, error) {
	if _, err := command.Run("go", "version"); err != nil {
		return nil, fmt.Errorf("go is not installed or not in PATH: %w", err)
	}
	return &Gorelease{
		rootDir:       ".",
		git:           git,
		log:           func(...any) {},
		consoleOutput: func(s string) { fmt.Println(s) },
	}, nil
}

// SetRootDir sets the root directory for operations.
func (g *Gorelease) SetRootDir(path string) { g.rootDir = path }

// SetLog sets the logger function.
func (g *Gorelease) SetLog(fn func(...any)) {
	if fn != nil {
		g.log = fn
	}
}

// SetConsoleOutput sets the function for console output.
func (g *Gorelease) SetConsoleOutput(fn func(string)) { g.consoleOutput = fn }
