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
var ErrBinaryReleaseIsCI = errors.New("gorelease: binaries are released by .github/workflows/release.yml (gorelease.BinaryRelease) on every pushed tag; gorelease [tag] publishes only app images")

// GitClient is the minimal git interface gorelease needs.
type GitClient interface {
	GetLatestTag() (string, error)
}

// GitHubClient is the minimal GitHub interface needed to publish an app release.
type GitHubClient interface {
	RepoInfo(repoRef string) (owner, name, visibility string, err error)
	CreateRelease(tag string, assets []string, targetRepo string) (string, error)
}

// Gorelease publishes a webtyp app's signed image release (ReleaseApp, BuildImage).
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

// ParseReleaseArgs parses gorelease CLI: gorelease [tag]
// Returns tag (may be empty) and isHelp.
func ParseReleaseArgs(args []string) (tag string, isHelp bool) {
	if len(args) > 1 {
		switch args[1] {
		case "help", "-help", "--help", "h", "-h", "?", "-?":
			return "", true
		}
		tag = args[1]
	}
	return
}
