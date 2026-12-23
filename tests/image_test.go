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
	testErr        error
	repoOut        string
	repoErr        error
	inspectOut     string
	inspectErr     error
	requireMigrate bool
	builtPkgs      []string
	ghStatusOut    string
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
	case "gotest ":
		return "", d.testErr
	case "gh repo":
		return d.repoOut, d.repoErr
	case "gh auth":
		if args[1] == "token" {
			return "gho_test\n", nil
		}
		return d.ghStatusOut, nil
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

func (d *imageTestDeps) Site(rootDir, outDir, appName string) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "index.html"), []byte("hi"), 0644)
}

type fakeGit struct { tag string }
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
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{})
	if !errors.Is(err, gorelease.ErrNotApp) {
		t.Errorf("got %v, want %v", err, gorelease.ErrNotApp)
	}
}

func TestImage_DirtyTree(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)
	deps := &imageTestDeps{statusOut: " M x.go\n"}
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if !errors.Is(err, gorelease.ErrDirtyTree) {
		t.Errorf("got %v, want %v", err, gorelease.ErrDirtyTree)
	}
}

func TestImage_TagNotAtHead(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)
	deps := &imageTestDeps{headOut: "abc123\n", tagOut: "def456\n"}
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if !errors.Is(err, gorelease.ErrTagNotAtHead) {
		t.Errorf("got %v, want %v", err, gorelease.ErrTagNotAtHead)
	}
}

func TestImage_TestsFail(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)
	deps := &imageTestDeps{headOut: "abc123\n", tagOut: "abc123\n", testErr: errors.New("boom")}
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if !errors.Is(err, gorelease.ErrTestsFailed) {
		t.Errorf("got %v, want ErrTestsFailed", err)
	}
}

func TestImage_Builds(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut: "abc123\n",
		tagOut: "abc123\n",
		repoOut: "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}

	img, err := g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if err != nil {
		t.Fatal(err)
	}

	wantName := "ghcr.io/acme/shop"
	wantTag := "v1.2.0"
	wantDigest := "sha256:1234567890123456789012345678901234567890123456789012345678901234"

	if img.Name != wantName { t.Errorf("Name = %q, want %q", img.Name, wantName) }
	if img.Tag != wantTag { t.Errorf("Tag = %q, want %q", img.Tag, wantTag) }
	if img.Digest != wantDigest { t.Errorf("Digest = %q, want %q", img.Digest, wantDigest) }

	wantRef := "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234"
	if img.Reference() != wantRef {
		t.Errorf("Reference() = %q, want %q", img.Reference(), wantRef)
	}
}

func TestImage_NoMigrate(t *testing.T) {
	dir := setupApp(t, false)
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut: "abc123\n",
		tagOut: "abc123\n",
		repoOut: "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}

	img, err := g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if err != nil {
		t.Fatal(err)
	}
	if img.Name == "" { t.Error("expected non-empty image") }
}

func TestImage_NoDigest(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut: "abc123\n",
		tagOut: "abc123\n",
		repoOut: "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop:v1.2.0\n",
	}

	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if !errors.Is(err, gorelease.ErrNoDigest) {
		t.Errorf("got %v, want %v", err, gorelease.ErrNoDigest)
	}
}

func TestImage_LatestTag(t *testing.T) {
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{tag: "v1.2.0"})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut: "abc123\n",
		tagOut: "abc123\n",
		repoOut: "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}

	img, err := g.BuildImage("", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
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
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:        "abc123\n",
		tagOut:         "abc123\n",
		repoOut:        "acme/Shop\n",
		inspectOut:     "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
		requireMigrate: true,
	}

	if _, err := g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site}); err != nil {
		t.Fatal(err)
	}
	if len(deps.builtPkgs) < 2 || deps.builtPkgs[1] != "./migrate" {
		t.Errorf("builtPkgs = %v, want ./migrate", deps.builtPkgs)
	}
}

func TestImage_BuildsMigrateFromCmd(t *testing.T) {
	dir := setupAppWithMigrateDir(t, filepath.Join("cmd", "migrate"))
	g, err := gorelease.New(fakeGit{})
	if err != nil { t.Fatal(err) }
	g.SetRootDir(dir)

	deps := &imageTestDeps{
		headOut:        "abc123\n",
		tagOut:         "abc123\n",
		repoOut:        "acme/Shop\n",
		inspectOut:     "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
		requireMigrate: true,
	}

	if _, err := g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site}); err != nil {
		t.Fatal(err)
	}
	if len(deps.builtPkgs) < 2 || deps.builtPkgs[1] != "./cmd/migrate" {
		t.Errorf("builtPkgs = %v, want ./cmd/migrate", deps.builtPkgs)
	}
}

func TestImage_PushSignsInWithTheGhSession(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{
		headOut:     "abc123\n",
		tagOut:      "abc123\n",
		repoOut:     "acme/shop\n",
		ghStatusOut: "  - Token scopes: 'repo', 'write:packages'\n",
		inspectOut:  "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}
	if _, err := g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site}); err != nil {
		t.Fatal(err)
	}
	want := base64.StdEncoding.EncodeToString([]byte("x:gho_test"))
	if !strings.Contains(deps.pushConfig, `"ghcr.io"`) || !strings.Contains(deps.pushConfig, want) {
		t.Fatalf("docker push did not get the gh token for ghcr.io: %s", deps.pushConfig)
	}
	if _, err := os.Stat(deps.pushConfigDir); !os.IsNotExist(err) {
		t.Fatalf("temporary DOCKER_CONFIG left on disk: %v", err)
	}
}

func TestImage_NoPackagesScope(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	dir := setupApp(t, true)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	deps := &imageTestDeps{
		headOut:     "abc123\n",
		tagOut:      "abc123\n",
		repoOut:     "acme/shop\n",
		ghStatusOut: "  - Token scopes: 'delete_repo', 'read:org', 'repo'\n",
	}
	_, err = g.BuildImage("v1.2.0", gorelease.AppDeps{Run: deps.Run, Site: deps.Site})
	if !errors.Is(err, gorelease.ErrNoPackagesScope) {
		t.Fatalf("got %v, want ErrNoPackagesScope", err)
	}
	if !strings.Contains(err.Error(), "gh auth refresh -h github.com -s write:packages") {
		t.Fatalf("error does not name the command: %v", err)
	}
}
