package main

import (
	"fmt"
	"os"
	gitmod "webtyp.com/git"

	"webtyp.com/gorelease"
	keyring "webtyp.com/keyring/auto"
)

// Version is set by the release workflow (-X main.Version=<tag>).
var Version string

func main() {
	if Version != "" {
		gorelease.Version = Version
	}
	usage := func() {
		fmt.Fprintf(os.Stderr, `gorelease - publish a webtyp app's signed image release

Usage:
    gorelease [tag]
    gorelease image [tag]
    gorelease key
    gorelease version

Commands:
    [tag]      In a webtyp app: build the image, sign the manifest and compose.yaml, create the Release in the same repository.
    image [tag] — build the app's container image (linux/amd64), push it to ghcr.io and print it pinned by digest. Needs Docker and 'gh auth refresh -s write:packages' once.
    key        Print the publisher's public key (update.pub) in base64 and exit
    version    Print GORELEASE_VERSION and exit

Binaries are never released from this machine: each repository's .github/workflows/release.yml
(generated from gorelease.BinaryRelease) builds, signs keyless and publishes them on every pushed tag.
`)
	}

	// Handle version subcommand before ParseReleaseArgs
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Printf("GORELEASE_VERSION=%s\n", gorelease.Version)
		os.Exit(0)
	}

	if len(os.Args) > 1 && os.Args[1] == "key" {
		kr, err := keyring.NewKeyring("gorelease")
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		pub, err := gorelease.PublicKeyText(kr)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println(pub)
		os.Exit(0)
	}

	if len(os.Args) > 1 && os.Args[1] == "image" {
		git, err := gitmod.NewGit()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		g, err := gorelease.New(git)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}

		var tag string
		if len(os.Args) > 2 {
			tag = os.Args[2]
		}

		img, err := g.BuildImage(tag, gorelease.AppDeps{})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(img.Reference())
		os.Exit(0)
	}

	tag, isHelp := gorelease.ParseReleaseArgs(os.Args)

	if isHelp {
		usage()
		os.Exit(0)
	}

	git, err := gitmod.NewGit()
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	log := func(args ...any) { fmt.Println(args...) }

	// In CI the runner provides GH_TOKEN/GITHUB_TOKEN; keyring is unavailable.
	// When a token is present we bypass the keyring-based OAuth device flow
	// and let `gh` authenticate via the environment variable.
	ghToken := os.Getenv("GH_TOKEN")
	if ghToken == "" {
		ghToken = os.Getenv("GITHUB_TOKEN")
	}

	var gh *gitmod.GitHub
	if ghToken != "" {
		// CI mode: gh CLI will pick up GH_TOKEN automatically.
		gh = &gitmod.GitHub{}
		gh.SetLog(log)
		// Still allow git auth retries to use the token-backed gh session.
		// Fallback to no-op retrier if keyring is unavailable.
		if kr, err := keyring.NewKeyring("gorelease"); err == nil {
			auth := gitmod.NewGitHubOAuth()
			auth.SetStore(kr)
			git.SetAuthRetrier(auth)
		}
	} else {
		auth := gitmod.NewGitHubOAuth()
		kr, err := keyring.NewKeyring("gorelease")
		if err != nil {
			fmt.Println("Error:", err)
			os.Exit(1)
		}
		auth.SetStore(kr)
		git.SetAuthRetrier(auth)

		gh, err = gitmod.NewGitHub(log, kr)
		if err != nil {
			fmt.Println("GitHub error:", err)
			os.Exit(1)
		}
	}

	goHandler, err := gorelease.New(git)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	goHandler.SetLog(log)
	goHandler.SetConsoleOutput(func(s string) { fmt.Println(s) })

	if gorelease.IsApp(".") {
		kr, err := keyring.NewKeyring("gorelease")
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		if err := goHandler.ReleaseApp(tag, gh, kr, gorelease.AppDeps{}); err != nil {
			fmt.Println("Release failed:", err)
			os.Exit(1)
		}
	} else {
		fmt.Println("Release failed:", gorelease.ErrBinaryReleaseIsCI)
		os.Exit(1)
	}
}
