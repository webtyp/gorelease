package gorelease

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"webtyp.com/deploy"
	gitmod "webtyp.com/git"
	"webtyp.com/lang"
	"webtyp.com/selfupdate"
	"webtyp.com/update"
)

// ThisComputer is the CI of a self-hosted app whose versions are built on the computer that publishes them and go
// straight to the server through its local network: nothing travels to the internet and back. The server takes them
// because that computer's key is in its list (selfupdate.Receive).
const ThisComputer deploy.CIID = "webtyp.com/gorelease.ThisComputer"

// CommandAppImage is the gorelease subcommand LocalBuild runs: gorelease app-image <tag> <dir>.
const CommandAppImage = "app-image"

// ImageFile is the name of the compressed image BuildAppImage writes.
const ImageFile = "image.tar.gz"

// BuildAppImage builds the image of tag like BuildAppRelease but keeps it here: it writes ImageFile and compose.yaml
// into outDir. It needs no registry, token or internet, and signs nothing.
// Example: err := g.BuildAppImage("v1.2.0", "dist", gorelease.AppDeps{})
func (g *Gorelease) BuildAppImage(tag, outDir string, deps AppDeps) error {
	plan, err := g.selfHostPlan()
	if err != nil {
		return err
	}
	built, err := g.buildLocalImage(tag, deps)
	if err != nil {
		return err
	}
	compose, err := composeOf(plan, built.repo)
	if err != nil {
		return err
	}
	if err := writeFiles(outDir, map[string][]byte{update.ComposeAsset: compose}); err != nil {
		return err
	}
	plain := filepath.Join(outDir, "image.tar")
	defer os.Remove(plain)
	if _, err := deps.run()("", nil, "docker", "save", "-o", plain, built.ref()); err != nil {
		return err
	}
	if err := compressFile(plain, filepath.Join(outDir, ImageFile)); err != nil {
		return err
	}
	g.consoleOutput("✅ Image → " + built.ref())
	return nil
}

// compressFile favours speed: the file crosses a local network once.
func compressFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(out, gzip.BestSpeed) // only an invalid level fails
	_, err = io.Copy(z, in)
	return errors.Join(err, z.Close(), out.Close())
}

// LocalBuildConfig configures LocalBuild.
type LocalBuildConfig struct {
	RootDir    string
	PrivateKey []byte // signs each version; the server knows its public half (selfupdate.Direct.Publisher)
	// Run runs git, go and docker in dir and returns stdout; nil = the real commands.
	Run func(dir, name string, args ...string) (string, error)
	// Log says what it is doing: a build takes around half a minute. nil = discarded.
	Log func(...any)
}

// LocalBuild implements deploy.CI on the computer that publishes (ThisComputer).
type LocalBuild struct {
	cfg LocalBuildConfig
	tag func() (string, error)

	mu      sync.Mutex
	version string // the one built last
	pack    []byte
}

var _ deploy.CI = (*LocalBuild)(nil)

// NewLocalBuild creates the CI that builds here.
// Example: ci, err := gorelease.NewLocalBuild(gorelease.LocalBuildConfig{RootDir: ".", PrivateKey: key})
func NewLocalBuild(cfg LocalBuildConfig) (*LocalBuild, error) {
	if cfg.RootDir == "" {
		return nil, errors.New("gorelease: RootDir is required")
	}
	if len(cfg.PrivateKey) == 0 {
		return nil, errors.New("gorelease: PrivateKey is required")
	}
	if cfg.Run == nil {
		cfg.Run = defaultRun
	}
	if cfg.Log == nil {
		cfg.Log = func(...any) {}
	}
	return &LocalBuild{cfg: cfg, tag: (&CI{rootDir: cfg.RootDir, run: cfg.Run}).headTag}, nil
}

func (b *LocalBuild) ID() deploy.CIID { return ThisComputer }

// Check asks for the two things a build here needs: Docker and a version.
func (b *LocalBuild) Check(deploy.Plan, deploy.Job) ([]deploy.Missing, error) {
	var missing []deploy.Missing
	if _, err := b.cfg.Run(b.cfg.RootDir, "docker", "info", "--format", "{{.ServerVersion}}"); err != nil {
		missing = append(missing, deploy.Missing{
			Item:  lang.Text("Docker on this computer"),
			Why:   lang.Text("In this mode this computer builds the version and sends it to the server"),
			Fix:   deploy.FixManual,
			Steps: []lang.Text{lang.Text("Install Docker or start it, or choose another deployment mode")},
		})
	}
	if _, err := b.tag(); errors.Is(err, ErrTagNotAtHead) {
		missing = append(missing, missingTag())
	} else if err != nil {
		return nil, err
	}
	return missing, nil
}

func (b *LocalBuild) Provision(deploy.Plan, deploy.Job) error { return nil }

func (b *LocalBuild) Secrets(deploy.Plan) deploy.Destination { return nil }

// Release builds the tag at HEAD; when it returns the version is ready to be sent (Package).
func (b *LocalBuild) Release(deploy.Plan) (deploy.Run, error) {
	tag, err := b.tag()
	if err != nil {
		return deploy.Run{}, err
	}
	if _, err := b.Package(tag); err != nil {
		return deploy.Run{}, err
	}
	return deploy.Run{ID: tag}, nil
}

// Status is always done: Release returns when the build ends.
func (b *LocalBuild) Status(deploy.Run) (deploy.RunState, error) { return deploy.RunSucceeded, nil }

// Package is version built and signed, as the server reads it. The one built last is not built again.
// It is built from its tag in a folder of its own, so what a person has not committed yet never reaches the server, and
// by the gorelease the app pins in its go.mod, as GitHub does. The key never enters that process.
func (b *LocalBuild) Package(version string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.version == version {
		return b.pack, nil
	}
	origin, err := b.cfg.Run(b.cfg.RootDir, "git", "config", "--get", "remote.origin.url")
	if err != nil {
		return nil, err
	}
	repo, err := gitmod.RepoOfGitHubURL(origin)
	if err != nil {
		return nil, ErrNoOrigin
	}
	tmp, err := os.MkdirTemp("", "gorelease-local-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	started := time.Now()
	b.cfg.Log("building", version, "on this computer")
	source, out := filepath.Join(tmp, "source"), filepath.Join(tmp, "out")
	if _, err := b.cfg.Run(b.cfg.RootDir, "git", "worktree", "add", "--detach", source, version); err != nil {
		return nil, err
	}
	defer b.cfg.Run(b.cfg.RootDir, "git", "worktree", "remove", "--force", source)
	if _, err := b.cfg.Run(source, "go", "run", cliPackage, CommandAppImage, version, out); err != nil {
		if strings.Contains(err.Error(), "gorelease - build a webtyp app") { // it answered with its help
			return nil, fmt.Errorf("%w: %w", ErrOldGorelease, err)
		}
		return nil, err
	}
	compose, err := os.ReadFile(filepath.Join(out, update.ComposeAsset))
	if err != nil {
		return nil, err
	}
	image, err := os.ReadFile(filepath.Join(out, ImageFile))
	if err != nil {
		return nil, err
	}
	pack, err := selfupdate.SentVersion{Version: version, Repo: repo, Compose: compose, Image: image}.Pack(b.cfg.PrivateKey)
	if err != nil {
		return nil, err
	}
	b.cfg.Log(fmt.Sprintf("%s built in %d s: %d MB to send", version, int(time.Since(started).Seconds()), len(pack)>>20))
	b.version, b.pack = version, pack
	return pack, nil
}

// ErrOldGorelease: the app pins a gorelease that cannot build here yet.
var ErrOldGorelease = errors.New("gorelease: update webtyp.com/gorelease in the app's go.mod to build its versions on this computer")
