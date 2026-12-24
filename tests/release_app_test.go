package gorelease_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"webtyp.com/deploy"
	"webtyp.com/gorelease"
	"webtyp.com/selfupdate"
	"webtyp.com/update"
)

const validDeployGo = `//go:build deploy

package config

import (
	"webtyp.com/deploy"
	"webtyp.com/gorelease"
	"webtyp.com/selfupdate"
)

func Deploy() deploy.Plan {
	return deploy.Plan{
		Name:   "acme-shop",
		Domain: "app.example.com",
		Target: selfupdate.Server,
		CI:     gorelease.Actions,
	}
}
`

func setupAppWithDeploy(t *testing.T, deploySrc string) string {
	t.Helper()
	dir := setupApp(t, true)
	if deploySrc != "" {
		cfgDir := filepath.Join(dir, "config")
		if err := os.MkdirAll(cfgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "deploy.go"), []byte(deploySrc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestActions_ID(t *testing.T) {
	if gorelease.Actions != "webtyp.com/gorelease.Actions" {
		t.Fatalf("got %q", gorelease.Actions)
	}
}

func TestBuildAppRelease_NoDeployFile(t *testing.T) {
	dir := setupAppWithDeploy(t, "")
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	if err := g.BuildAppRelease("v1.2.0", t.TempDir(), gorelease.AppDeps{}); !errors.Is(err, deploy.ErrNoPlan) {
		t.Fatalf("got %v, want deploy.ErrNoPlan", err)
	}
}

func TestBuildAppRelease_WrongTarget(t *testing.T) {
	bad := `//go:build deploy

package config

import (
	"webtyp.com/deploy"
	"webtyp.com/goflare"
	"webtyp.com/gorelease"
)

func Deploy() deploy.Plan {
	return deploy.Plan{
		Name:   "acme-shop",
		Domain: "app.example.com",
		Target: goflare.Worker,
		CI:     gorelease.Actions,
	}
}
`
	dir := setupAppWithDeploy(t, bad)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	if err := g.BuildAppRelease("v1.2.0", t.TempDir(), gorelease.AppDeps{}); !errors.Is(err, gorelease.ErrNotSelfHost) {
		t.Fatalf("got %v, want ErrNotSelfHost", err)
	}
}

// D41: the workflow's build step leaves compose.yaml and manifest.txt for the checksums the workflow signs; a server
// accepts the manifest only through those checksums, and the manifest's compose digest covers compose.yaml.
func TestBuildAppRelease_WritesTheFilesTheSignatureCovers(t *testing.T) {
	dir := setupAppWithDeploy(t, validDeployGo)
	g, err := gorelease.New(fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	g.SetRootDir(dir)
	g.SetConsoleOutput(func(string) {})
	deps := &imageTestDeps{
		headOut:    "abc123\n",
		tagOut:     "abc123\n",
		repoOut:    "acme/Shop\n",
		inspectOut: "ghcr.io/acme/shop@sha256:1234567890123456789012345678901234567890123456789012345678901234\n",
	}
	out := t.TempDir()
	if err := g.BuildAppRelease("v1.2.0", out, deps.appDeps(t)); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	manifest, compose := read(update.ManifestAsset), read(update.ComposeAsset)
	sum := sha256.Sum256(manifest)
	m, err := update.ManifestOfChecksums(manifest, []byte(hex.EncodeToString(sum[:])+"  "+update.ManifestAsset+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "v1.2.0" || m.Image != "ghcr.io/acme/shop" {
		t.Fatalf("unexpected manifest: %+v", m)
	}
	if err := m.CheckCompose(compose); err != nil {
		t.Fatal(err)
	}
	want, err := selfupdate.ComposeFile(selfupdate.App{Name: "acme-shop", Domain: "app.example.com", Repo: "acme/shop"})
	if err != nil {
		t.Fatal(err)
	}
	if string(compose) != string(want) {
		t.Fatal("compose.yaml mismatch")
	}
	if _, err := os.Stat(filepath.Join(out, update.SignatureAsset)); !os.IsNotExist(err) {
		t.Fatal("nothing is signed on the build machine: no manifest.sig")
	}
}
