package gorelease

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"webtyp.com/deploy"
	"webtyp.com/ghaction"
	"webtyp.com/selfupdate"
	"webtyp.com/update"
)

// Actions is the CI of a self-hosted app (D41): the app repository's .github/workflows/release.yml
// (AppReleaseWorkflow) builds the image, writes compose.yaml and the manifest, signs them keyless and creates the
// Release on every pushed v* tag. No key exists on the developer's machine; the server's supervisor accepts only what
// that workflow signed for that tag.
// Example (config/deploy.go): return deploy.Plan{Name: "shop", Domain: "app.example.com", Target: selfupdate.Server, CI: gorelease.Actions}
const Actions deploy.CIID = "webtyp.com/gorelease.Actions"

// CommandApp is the gorelease subcommand AppReleaseWorkflow runs: gorelease app <tag> <dir>.
const CommandApp = "app"

// cliPackage runs at the gorelease version the app's go.mod pins: the release build is reproducible from the tag.
const cliPackage = "webtyp.com/gorelease/cmd/gorelease"

// ErrNotSelfHost: config/deploy.go does not target selfupdate.Server.
var ErrNotSelfHost = errors.New("gorelease: config/deploy.go Target must be selfupdate.Server")

// AppReleaseWorkflow is the release workflow of a self-hosted webtyp app, to be written at
// .github/workflows/update.ReleaseWorkflowFile (the Actions CI writes it): the same recipe as every binary release,
// whose build step is BuildAppRelease. The image is pushed with the workflow's own token (packages: write).
func AppReleaseWorkflow() ghaction.Workflow {
	build := []ghaction.WorkflowStep{{
		Name: "Build and push the app image, write its manifest", Shell: "bash",
		Env: []ghaction.KeyValue{{Key: "GITHUB_TOKEN", Value: registryTokenValue}},
		Run: fmt.Sprintf(`set -euo pipefail
go run %s %s "${GITHUB_REF_NAME}" %s`, cliPackage, CommandApp, releaseDistDir),
	}}
	return releaseRecipe{packages: true, build: build}.workflow()
}

// BuildAppRelease is the build step of AppReleaseWorkflow: it builds and pushes the app image for tag (BuildImage)
// and writes compose.yaml and manifest.txt into outDir. The workflow then lists them in checksums.txt and signs it
// keyless; the manifest carries the image digest and the compose digest, so that one signature covers all three.
// Example: err := g.BuildAppRelease("v1.2.0", "dist", gorelease.AppDeps{})
func (g *Gorelease) BuildAppRelease(tag, outDir string, deps AppDeps) error {
	plan, err := g.selfHostPlan()
	if err != nil {
		return err
	}
	img, err := g.BuildImage(tag, deps)
	if err != nil {
		return err
	}
	compose, err := composeOf(plan, strings.TrimPrefix(img.Name, imageRegistry))
	if err != nil {
		return err
	}
	manifest, err := update.EncodeManifest(update.Manifest{
		Version:       img.Tag,
		Image:         img.Name,
		Digest:        img.Digest,
		ComposeDigest: update.Digest(compose),
	})
	if err != nil {
		return err
	}
	if err := writeFiles(outDir, map[string][]byte{update.ComposeAsset: compose, update.ManifestAsset: manifest}); err != nil {
		return err
	}
	g.consoleOutput("✅ Release files → " + outDir)
	return nil
}

func (g *Gorelease) selfHostPlan() (deploy.Plan, error) {
	plan, err := deploy.Scan(g.rootDir)
	if err == nil && plan.Target != selfupdate.Server {
		err = ErrNotSelfHost
	}
	return plan, err
}

func composeOf(plan deploy.Plan, repo string) ([]byte, error) {
	return selfupdate.ComposeFile(selfupdate.App{Name: plan.Name, Domain: plan.Domain, Repo: repo})
}

func writeFiles(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
