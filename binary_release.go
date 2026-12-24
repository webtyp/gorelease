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
	Image          string   // also build ./Dockerfile (linux/amd64; it copies dist/<command>-linux-amd64, already built) and push it as <Image>:<tag>; the release names it pinned by digest in update.ImageAsset, covered by the signature
}

// Workflow is the release workflow of r, to be written at .github/workflows/update.ReleaseWorkflowFile.
func (r BinaryRelease) Workflow() ghaction.Workflow {
	build := []ghaction.WorkflowStep{{Name: "Build the release binaries", Shell: "bash", Run: r.buildRun()}}
	if r.Image != "" {
		build = append(build, ghaction.WorkflowStep{
			Name: "Build and push the image", Shell: "bash",
			Env: []ghaction.KeyValue{{Key: "REGISTRY_TOKEN", Value: registryTokenValue}},
			Run: r.imageRun(),
		})
	}
	var after []ghaction.WorkflowStep
	if r.MovesActionTag != "" {
		after = append(after, ghaction.WorkflowStep{Name: "Move the " + r.MovesActionTag + " action tag", Shell: "bash", Run: `set -euo pipefail
git tag -f ` + r.MovesActionTag + ` "${GITHUB_SHA}"
git push origin -f ` + r.MovesActionTag})
	}
	return releaseRecipe{privateModules: r.PrivateModules, publishTo: r.PublishTo, packages: r.Image != "", build: build, after: after}.workflow()
}

// registryTokenValue is the workflow's own token: with packages: write it pushes to the repository's ghcr.io package.
const registryTokenValue = "${{ secrets.GITHUB_TOKEN }}"

// releaseRecipe is what every webtyp release workflow shares (BinaryRelease, AppRelease): on each pushed v* tag,
// check out, authenticate private modules, set up Go, run build (which fills dist/), write update.ChecksumsAsset over
// dist/, sign it keyless (update.ChecksumsBundleAsset names this repository, update.ReleaseWorkflowFile and the tag)
// and create the release once, whole; then after.
type releaseRecipe struct {
	privateModules bool
	publishTo      string
	packages       bool // build pushes an image to ghcr.io
	build          []ghaction.WorkflowStep
	after          []ghaction.WorkflowStep
}

func (r releaseRecipe) workflow() ghaction.Workflow {
	useReleaseToken := r.privateModules || r.publishTo != ""
	token := "${{ secrets.GITHUB_TOKEN }}"
	contents := "write"
	if useReleaseToken {
		token = fmt.Sprintf("${{ secrets.%s }}", ReleaseTokenSecret)
		contents = "read" // the release is written with the release token, not with GITHUB_TOKEN
	}

	steps := []ghaction.WorkflowStep{ghaction.CheckoutWithTags()}
	var env []ghaction.KeyValue
	if r.privateModules {
		env = []ghaction.KeyValue{{Key: "GOPRIVATE", Value: "webtyp.com"}}
		steps = append(steps, ghaction.WorkflowStep{
			Name: "Authenticate git for private modules", Shell: "bash",
			Env: []ghaction.KeyValue{{Key: ReleaseTokenSecret, Value: token}},
			Run: `set -euo pipefail
git config --global url."https://x-access-token:${` + ReleaseTokenSecret + `}@github.com/".insteadOf "https://github.com/"`,
		})
	}
	steps = append(steps, ghaction.SetupGoStep())
	steps = append(steps, r.build...)
	steps = append(steps,
		ghaction.WorkflowStep{Name: "Write the checksums", Shell: "bash", Run: fmt.Sprintf(`set -euo pipefail
(cd %s && sha256sum * > %s)
ls -l %s`, releaseDistDir, update.ChecksumsAsset, releaseDistDir)},
		ghaction.WorkflowStep{Name: "Install cosign", Uses: update.CosignInstallerAction},
		ghaction.WorkflowStep{Name: "Sign the checksums (keyless)", Shell: "bash", Run: fmt.Sprintf(`set -euo pipefail
cosign sign-blob --yes --new-bundle-format --bundle %s/%s %s/%s`, releaseDistDir, update.ChecksumsBundleAsset, releaseDistDir, update.ChecksumsAsset)},
		ghaction.WorkflowStep{Name: "Publish the release", Shell: "bash", Env: []ghaction.KeyValue{{Key: "GH_TOKEN", Value: token}}, Run: publishRun(r.publishTo)},
	)
	steps = append(steps, r.after...)

	permissions := map[string]string{"contents": contents, "id-token": "write"}
	if r.packages {
		permissions["packages"] = "write"
	}
	return ghaction.Workflow{
		Name:        "Release",
		On:          ghaction.On{Push: &ghaction.Push{Tags: []string{"v*"}}},
		Permissions: permissions,
		Jobs: map[string]ghaction.Job{
			"release": {RunsOn: ghaction.DefaultRunsOn, Env: env, Steps: steps},
		},
	}
}

// imageRun builds ./Dockerfile over the binaries already in dist (one build, no toolchain or git in the image), pushes
// <Image>:<tag> and writes its digest-pinned reference into the release before the checksums are
// taken, so the signature covers which image the release is: a consumer pulls the digest, never a moving tag.
func (r BinaryRelease) imageRun() string {
	registry := r.Image
	if i := strings.Index(registry, "/"); i >= 0 {
		registry = registry[:i]
	}
	return fmt.Sprintf(`set -euo pipefail
echo "${REGISTRY_TOKEN}" | docker login %s -u "${GITHUB_ACTOR}" --password-stdin
docker build --platform linux/amd64 -t "%s:${GITHUB_REF_NAME}" .
docker push "%s:${GITHUB_REF_NAME}"
docker inspect --format '{{index .RepoDigests 0}}' "%s:${GITHUB_REF_NAME}" > %s/%s
cat %s/%s`, registry, r.Image, r.Image, r.Image, releaseDistDir, update.ImageAsset, releaseDistDir, update.ImageAsset)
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
	return strings.TrimSuffix(b.String(), "\n")
}

// publishRun creates the release once with every asset. Public webtyp repositories have immutable releases: a rerun
// for a tag that already has one fails instead of replacing its files.
func publishRun(publishTo string) string {
	repo := ""
	if publishTo != "" {
		repo = " --repo " + publishTo
	}
	return `set -euo pipefail
gh release create "${GITHUB_REF_NAME}" ` + releaseDistDir + `/* --title "${GITHUB_REF_NAME}" --notes "${GITHUB_REF_NAME}"` + repo
}
