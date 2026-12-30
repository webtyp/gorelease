package gorelease_test

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"webtyp.com/crypto/asym"
	"webtyp.com/deploy"
	"webtyp.com/gorelease"
	"webtyp.com/update"
)

// fakeBuilder answers the commands of LocalBuild; the pinned gorelease writes what the real one writes.
type fakeBuilder struct {
	tag, buildErr, dockerErr string
	source                   string   // the folder the version was built in
	ran                      []string // name and first argument of each command
}

func (f *fakeBuilder) run(dir, name string, args ...string) (string, error) {
	f.ran = append(f.ran, name+" "+args[0])
	switch name + " " + args[0] {
	case "git tag":
		return f.tag, nil
	case "git config":
		return "git@github.com:acme/shop.git\n", nil
	case "git worktree":
		if args[1] == "add" {
			f.source = args[3]
			return "", os.MkdirAll(f.source, 0o755)
		}
		return "", nil
	case "docker info":
		if f.dockerErr != "" {
			return "", errors.New(f.dockerErr)
		}
		return "", nil
	case "go run":
		if f.buildErr != "" {
			return "", errors.New(f.buildErr)
		}
		out := args[4]
		if dir != f.source || args[2] != gorelease.CommandAppImage {
			return "", errors.New("not built from the tag's own folder")
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return "", err
		}
		return "", errors.Join(os.WriteFile(filepath.Join(out, update.ComposeAsset), []byte("services: {}\n"), 0o644),
			os.WriteFile(filepath.Join(out, gorelease.ImageFile), []byte("image"), 0o644))
	}
	return "", errors.New("unexpected command: " + name + " " + args[0])
}

func localBuild(t *testing.T, f *fakeBuilder) (*gorelease.LocalBuild, []byte) {
	t.Helper()
	pub, priv, err := asym.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	b, err := gorelease.NewLocalBuild(gorelease.LocalBuildConfig{RootDir: t.TempDir(), PrivateKey: priv, Run: f.run})
	if err != nil {
		t.Fatal(err)
	}
	return b, pub
}

// The version is built from its tag in a folder of its own, signed here, and built once.
func TestThisComputer_BuildsTheTagAndSignsIt(t *testing.T) {
	f := &fakeBuilder{tag: "v1.2.0\n"}
	b, pub := localBuild(t, f)
	if missing, err := b.Check(deploy.Plan{}, deploy.Job{}); err != nil || len(missing) != 0 {
		t.Fatalf("Check: %+v, %v", missing, err)
	}
	run, err := b.Release(deploy.Plan{})
	if err != nil || run.ID != "v1.2.0" {
		t.Fatalf("Release: %+v, %v", run, err)
	}
	if state, err := b.Status(run); err != nil || state != deploy.RunSucceeded {
		t.Fatalf("Status: %v, %v", state, err)
	}
	pack, err := b.Package("v1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	built := 0
	for _, c := range f.ran {
		if c == "go run" {
			built++
		}
	}
	if built != 1 || !slices.Contains(f.ran, "git worktree") {
		t.Fatalf("built %d times: %q", built, f.ran)
	}
	if !strings.Contains(string(gorelease.Dictionary()), "Docker on this computer") {
		t.Fatal("the steps it asks for have no translation to load")
	}
	files := map[string][]byte{}
	for r := tar.NewReader(bytes.NewReader(pack)); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		files[h.Name], _ = io.ReadAll(r)
	}
	m, err := update.VerifyManifest(files[update.ManifestAsset], files[update.SignatureAsset], pub)
	if err != nil || m.Version != "v1.2.0" || m.Image != "ghcr.io/acme/shop" || m.Digest != update.Digest([]byte("image")) {
		t.Fatalf("manifest = %+v, %v", m, err)
	}
	if _, err := os.Stat(filepath.Dir(f.source)); !os.IsNotExist(err) {
		t.Fatalf("the temporary folder stays: %v", err)
	}
}

func TestThisComputer_SaysWhatItLacks(t *testing.T) {
	b, _ := localBuild(t, &fakeBuilder{dockerErr: "Cannot connect to the Docker daemon"})
	missing, err := b.Check(deploy.Plan{}, deploy.Job{})
	if err != nil || len(missing) != 2 || missing[0].Item != "Docker on this computer" || missing[1].Item != "Git tag on HEAD" {
		t.Fatalf("%+v, %v", missing, err)
	}
	old, _ := localBuild(t, &fakeBuilder{tag: "v1.2.0", buildErr: "gorelease - build a webtyp app's release: exit status 2"})
	if _, err := old.Release(deploy.Plan{}); !errors.Is(err, gorelease.ErrOldGorelease) {
		t.Fatalf("an app with an old gorelease: %v", err)
	}
}

// The image stays in this computer: no push, no registry, no token.
func TestThisComputer_AppImageIsWrittenNotPushed(t *testing.T) {
	dir := setupAppWithDeploy(t, validDeployGo)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	fake := &imageTestDeps{headOut: "abc123\n", tagOut: "abc123\n", repoOut: "acme/Shop\n"}
	deps := fake.appDeps(t)
	t.Setenv("GITHUB_TOKEN", "")
	deps.Run = func(dir string, env []string, name string, args ...string) (string, error) {
		if name == "docker" && args[0] == "save" {
			if args[3] != "ghcr.io/acme/shop:v1.2.0" {
				return "", errors.New("saved another image: " + args[3])
			}
			return "", os.WriteFile(args[2], []byte("tar"), 0o644)
		}
		if name == "docker" && args[0] != "build" {
			return "", errors.New("not here: docker " + args[0])
		}
		return fake.Run(dir, env, name, args...)
	}
	out := t.TempDir()
	if err := g.BuildAppImage("v1.2.0", out, deps); err != nil {
		t.Fatal(err)
	}
	var names []string
	entries, _ := os.ReadDir(out)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, " "); got != update.ComposeAsset+" "+gorelease.ImageFile {
		t.Fatalf("files = %s", got)
	}
}
