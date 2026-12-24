package gorelease_test

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"webtyp.com/gorelease"
)

type imageTestDeps struct {
	statusOut      string
	statusErr      error
	headOut        string
	headErr        error
	tagOut         string
	tagErr         error
	repoOut        string
	repoErr        error
	inspectOut     string
	inspectErr     error
	requireMigrate bool
	builtPkgs      []string
	pushConfig     string // config.json seen by docker push
	pushConfigDir  string
}

func (d *imageTestDeps) Run(dir string, env []string, name string, args ...string) (string, error) {
	cmd := name
	if len(args) > 0 {
		cmd += " " + args[0]
	} else {
		cmd += " "
	}
	switch cmd {
	case "git status":
		return d.statusOut, d.statusErr
	case "git rev-parse":
		return d.headOut, d.headErr
	case "git rev-list":
		return d.tagOut, d.tagErr
	case "git config":
		return "https://github.com/" + d.repoOut, d.repoErr
	case "go build":
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "-o" {
				if err := os.WriteFile(args[i+1], []byte("bin"), 0o755); err != nil {
					return "", err
				}
			}
		}
		if len(args) > 0 {
			d.builtPkgs = append(d.builtPkgs, args[len(args)-1])
		}
		return "", nil
	case "docker build":
		// docker build --platform linux/amd64 -t <ref> <ctx>
		app := filepath.Join(args[5], "app")
		// the package is linked to the app repository, so its release workflow pushes with its own token
		if df, err := os.ReadFile(filepath.Join(args[5], "Dockerfile")); err != nil || !strings.Contains(string(df), "LABEL org.opencontainers.image.source=https://github.com/acme/shop\n") {
			return "", errors.New("Dockerfile lacks the source label: " + string(df))
		}
		for _, sub := range []string{"certs", "files"} {
			if _, err := os.Stat(filepath.Join(app, sub)); err != nil {
				return "", err
			}
		}
		if _, err := os.Stat(filepath.Join(app, "web", "public", "index.html")); err != nil {
			return "", err
		}
		if d.requireMigrate {
			if _, err := os.Stat(filepath.Join(app, "migrate")); err != nil {
				return "", err
			}
		}

		return "", nil
	case "docker push":
		for _, e := range env {
			if dir, ok := strings.CutPrefix(e, "DOCKER_CONFIG="); ok {
				b, err := os.ReadFile(filepath.Join(dir, "config.json"))
				if err != nil {
					return "", err
				}
				d.pushConfig, d.pushConfigDir = string(b), dir
			}
		}
		return "", nil
	case "docker inspect":
		return d.inspectOut, d.inspectErr
	default:
		return "", errors.New("unexpected command: " + cmd)
	}
}

// appDeps is the release workflow's environment: its own token to push, the app's mains already generated.
func (d *imageTestDeps) appDeps(t *testing.T) gorelease.AppDeps {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "gho_test")
	return gorelease.AppDeps{Run: d.Run, Site: d.Site, Generate: func(string) error { return nil }}
}

func (d *imageTestDeps) Site(rootDir, outDir, appName string) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "index.html"), []byte("hi"), 0644)
}

type fakeGit struct{ tag string }

func (g fakeGit) GetLatestTag() (string, error) { return g.tag, nil }

func setupAppWithMigrateDir(t *testing.T, migrateRelDir string) string {
	t.Helper()
	dir := t.TempDir()
	serverDir := filepath.Join(dir, "web", "server")
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "main.go"), []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	if migrateRelDir != "" {
		migrateDir := filepath.Join(dir, migrateRelDir)
		if err := os.MkdirAll(migrateDir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migrateDir, "main.go"), []byte("package main"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func setupApp(t *testing.T, withMigrate bool) string {
	t.Helper()
	if withMigrate {
		return setupAppWithMigrateDir(t, filepath.Join("cmd", "migrate"))
	}
	return setupAppWithMigrateDir(t, "")
}

func TestImage_NotApp(t *testing.T) {
	dir := t.TempDir() // no web/server/main.go
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{})
	if !errors.Is(err, gorelease.ErrNotApp) {
		t.Errorf("got %v, want %v", err, gorelease.ErrNotApp)
	}
}

func TestImage_DirtyTree(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{statusOut: " M x.go\n"}
	_, err = g.BuildImage("v1.2.0", deps.appDeps(t))
	if !errors.Is(err, gorelease.ErrDirtyTree) {
		t.Errorf("got %v, want %v", err, gorelease.ErrDirtyTree)
	}
}

func TestImage_TagNotAtHead(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{headOut: "abc123\n", tagOut: "def456\n"}
	_, err = g.BuildImage("v1.2.0", deps.appDeps(t))
	if !errors.Is(err, gorelease.ErrTagNotAtHead) {
		t.Errorf("got %v, want %v", err, gorelease.ErrTagNotAtHead)
	}
}

// C10: a clean checkout has no web/server/main.go (it is not committed); the build generates the app's mains with
// the pinned appkitc before anything else, so the image never carries an old generated main.
func TestImage_GeneratesTheMainsOfACleanCheckout(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	os.WriteFile(filepath.Join(dir, "config", "app.go"), []byte("package config\n\nvar App = 1\n"), 0o644)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{headOut: "abc123\n", tagOut: "abc123\n", repoOut: "acme/shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n"}
	appDeps := deps.appDeps(t)
	generated := false
	appDeps.Generate = func(root string) error {
		generated = true
		os.MkdirAll(filepath.Join(root, "web", "server"), 0o755)
		return os.WriteFile(filepath.Join(root, "web", "server", "main.go"), []byte("package main"), 0o644)
	}
	if _, err := g.BuildImage("v1.2.0", appDeps); err != nil || !generated {
		t.Fatalf("generated=%v err=%v", generated, err)
	}
}

func TestImage_Builds(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:    "abc123\n",
		tagOut:     "abc123\n",
		repoOut:    "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}

	img, err := g.BuildImage("v1.2.0", deps.appDeps(t))
	if err != nil {
		t.Fatal(err)
	}

	wantName := "ghcr.io/acme/shop"
	wantTag := "v1.2.0"
	wantDigest := "sha256:1234567890123456789012345678901234567890123456789012345678901234"

	if img.Name != wantName {
		t.Errorf("Name = %q, want %q", img.Name, wantName)
	}
	if img.Tag != wantTag {
		t.Errorf("Tag = %q, want %q", img.Tag, wantTag)
	}
	if img.Digest != wantDigest {
		t.Errorf("Digest = %q, want %q", img.Digest, wantDigest)
	}

	wantRef := "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234"
	if img.Reference() != wantRef {
		t.Errorf("Reference() = %q, want %q", img.Reference(), wantRef)
	}
}

func TestImage_NoMigrate(t *testing.T) {
	dir := setupApp(t, false)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:    "abc123\n",
		tagOut:     "abc123\n",
		repoOut:    "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}

	img, err := g.BuildImage("v1.2.0", deps.appDeps(t))
	if err != nil {
		t.Fatal(err)
	}
	if img.Name == "" {
		t.Error("expected non-empty image")
	}
}

func TestImage_NoDigest(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:    "abc123\n",
		tagOut:     "abc123\n",
		repoOut:    "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop:v1.2.0\n",
	}

	_, err = g.BuildImage("v1.2.0", deps.appDeps(t))
	if !errors.Is(err, gorelease.ErrNoDigest) {
		t.Errorf("got %v, want %v", err, gorelease.ErrNoDigest)
	}
}

func TestImage_LatestTag(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{tag: "v1.2.0"})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:    "abc123\n",
		tagOut:     "abc123\n",
		repoOut:    "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}

	img, err := g.BuildImage("", deps.appDeps(t))
	if err != nil {
		t.Fatal(err)
	}
	if img.Tag != "v1.2.0" {
		t.Errorf("got tag %q, want v1.2.0", img.Tag)
	}
}

func TestImage_BuildsMigrateFromRoot(t *testing.T) {
	dir := setupAppWithMigrateDir(t, "migrate")
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:        "abc123\n",
		tagOut:         "abc123\n",
		repoOut:        "acme/Shop\n",
		inspectOut:     "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
		requireMigrate: true,
	}

	if _, err := g.BuildImage("v1.2.0", deps.appDeps(t)); err != nil {
		t.Fatal(err)
	}
	if len(deps.builtPkgs) < 2 || deps.builtPkgs[1] != "./migrate" {
		t.Errorf("builtPkgs = %v, want ./migrate", deps.builtPkgs)
	}
}

func TestImage_BuildsMigrateFromCmd(t *testing.T) {
	dir := setupAppWithMigrateDir(t, filepath.Join("cmd", "migrate"))
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:        "abc123\n",
		tagOut:         "abc123\n",
		repoOut:        "acme/Shop\n",
		inspectOut:     "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
		requireMigrate: true,
	}

	if _, err := g.BuildImage("v1.2.0", deps.appDeps(t)); err != nil {
		t.Fatal(err)
	}
	if len(deps.builtPkgs) < 2 || deps.builtPkgs[1] != "./cmd/migrate" {
		t.Errorf("builtPkgs = %v, want ./cmd/migrate", deps.builtPkgs)
	}
}

func TestImage_PushSignsInWithTheWorkflowToken(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{
		headOut:    "abc123\n",
		tagOut:     "abc123\n",
		repoOut:    "acme/shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}
	if _, err := g.BuildImage("v1.2.0", deps.appDeps(t)); err != nil {
		t.Fatal(err)
	}
	want := base64.StdEncoding.EncodeToString([]byte("x:gho_test"))
	if !strings.Contains(deps.pushConfig, `"ghcr.io"`) || !strings.Contains(deps.pushConfig, want) {
		t.Fatalf("docker push did not get the registry token for ghcr.io: %s", deps.pushConfig)
	}
	if _, err := os.Stat(deps.pushConfigDir); !os.IsNotExist(err) {
		t.Fatalf("temporary DOCKER_CONFIG left on disk: %v", err)
	}
}

func TestImage_NoRegistryToken(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{headOut: "abc123\n", tagOut: "abc123\n", repoOut: "acme/shop\n"}
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site, Generate: func(string) error { return nil }})
	if !errors.Is(err, gorelease.ErrNoRegistryToken) {
		t.Fatalf("got %v, want ErrNoRegistryToken", err)
	}
}
