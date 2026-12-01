package gorelease

import (
	"fmt"
	"strings"

	"webtyp.com/ghaction"
	"webtyp.com/update"
)

// ReleaseTokenSecret names the repository secret a BinaryRelease needs when its modules include private webtyp.com
// repositories or it publishes to another repository: GITHUB_TOKEN can do neither.
const ReleaseTokenSecret = "RELEASE_TOKEN"

const releaseDistDir = "dist"

// BinaryRelease is the one recipe every webtyp binary release follows (audit D17): on each pushed v* tag it builds
// every listed command for update.ReleaseTargets as update.AssetName, writes update.ChecksumsAsset, signs it keyless
// with Sigstore (update.ChecksumsBundleAsset: the certificate names this repository, update.ReleaseWorkflowFile and
// the tag) and creates the release once, whole. A verifier accepts it with keyless.ReleaseOf(<repository>).
// A repository writes its .github/workflows/release.yml from Workflow() and keeps it in sync with a test.
//
//	gorelease.BinaryRelease{Commands: []string{"webtyp"}, PublishTo: "webtyp/app", PrivateModules: true}.Workflow()
type BinaryRelease struct {
	Commands       []string // directories under cmd/ to build, e.g. {"webtyp"}
	PublishTo      string   // "owner/repo" that receives the release; "" = the repository the workflow runs in
	PrivateModules bool     // webtyp.com modules include private repositories: skip the public proxy, authenticate git
	MovesActionTag string   // the repository is also a GitHub Action used as owner/repo@<tag> (e.g. "v1"): point that tag at each release
}

// Workflow is the release workflow of r, to be written at .github/workflows/update.ReleaseWorkflowFile.
func (r BinaryRelease) Workflow() ghaction.Workflow {
	useReleaseToken := r.PrivateModules || r.PublishTo != ""
	token := "${{ secrets.GITHUB_TOKEN }}"
	contents := "write"
	if useReleaseToken {
		token = fmt.Sprintf("${{ secrets.%s }}", ReleaseTokenSecret)
		contents = "read" // the release is written with the release token, not with GITHUB_TOKEN
	}

	steps := []ghaction.WorkflowStep{ghaction.CheckoutWithTags()}
	var env []ghaction.KeyValue
	if r.PrivateModules {
		env = []ghaction.KeyValue{{Key: "GOPRIVATE", Value: "webtyp.com"}}
		steps = append(steps, ghaction.WorkflowStep{
			Name: "Authenticate git for private modules", Shell: "bash",
			Env: []ghaction.KeyValue{{Key: ReleaseTokenSecret, Value: token}},
			Run: `set -euo pipefail
git config --global url."https://x-access-token:${` + ReleaseTokenSecret + `}@github.com/".insteadOf "https://github.com/"`,
		})
	}
	steps = append(steps,
		ghaction.SetupGoStep(),
		ghaction.WorkflowStep{Name: "Build the release binaries", Shell: "bash", Run: r.buildRun()},
		ghaction.WorkflowStep{Name: "Install cosign", Uses: update.CosignInstallerAction},
		ghaction.WorkflowStep{Name: "Sign the checksums (keyless)", Shell: "bash", Run: fmt.Sprintf(`set -euo pipefail
cosign sign-blob --yes --new-bundle-format --bundle %s/%s %s/%s`, releaseDistDir, update.ChecksumsBundleAsset, releaseDistDir, update.ChecksumsAsset)},
		ghaction.WorkflowStep{Name: "Publish the release", Shell: "bash", Env: []ghaction.KeyValue{{Key: "GH_TOKEN", Value: token}}, Run: r.publishRun()},
	)
	if r.MovesActionTag != "" {
		steps = append(steps, ghaction.WorkflowStep{Name: "Move the " + r.MovesActionTag + " action tag", Shell: "bash", Run: `set -euo pipefail
git tag -f ` + r.MovesActionTag + ` "${GITHUB_SHA}"
git push origin -f ` + r.MovesActionTag})
	}

	return ghaction.Workflow{
		Name:        "Release",
		On:          ghaction.On{Push: &ghaction.Push{Tags: []string{"v*"}}},
		Permissions: map[string]string{"contents": contents, "id-token": "write"},
		Jobs: map[string]ghaction.Job{
			"release": {RunsOn: ghaction.DefaultRunsOn, Env: env, Steps: steps},
		},
	}
}

// buildRun builds each command for each target, one line per binary: the names come from update.AssetName, the same
// function the self-update and the installer download by.
func (r BinaryRelease) buildRun() string {
	var b strings.Builder
	b.WriteString("set -euo pipefail\nmkdir -p " + releaseDistDir + "\n")
	for _, cmd := range r.Commands {
		for _, t := range update.ReleaseTargets {
			fmt.Fprintf(&b, "CGO_ENABLED=0 GOOS=%s GOARCH=%s go build -trimpath -ldflags=\"-s -w -X main.Version=${GITHUB_REF_NAME}\" -o %s/%s ./cmd/%s\n",
				t.GOOS, t.GOARCH, releaseDistDir, update.AssetName(cmd, t), cmd)
		}
	}
	fmt.Fprintf(&b, "(cd %s && sha256sum * > %s)\nls -l %s", releaseDistDir, update.ChecksumsAsset, releaseDistDir)
	return b.String()
}

// publishRun creates the release once with every asset. Public webtyp repositories have immutable releases: a rerun
// for a tag that already has one fails instead of replacing its files.
func (r BinaryRelease) publishRun() string {
	repo := ""
	if r.PublishTo != "" {
		repo = " --repo " + r.PublishTo
	}
	return `set -euo pipefail
gh release create "${GITHUB_REF_NAME}" ` + releaseDistDir + `/* --title "${GITHUB_REF_NAME}" --notes "${GITHUB_REF_NAME}"` + repo
}
