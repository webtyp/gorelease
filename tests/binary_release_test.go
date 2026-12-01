package gorelease_test

import (
	"strings"
	"testing"

	"webtyp.com/gorelease"
	"webtyp.com/update"
)

// The one binary recipe (audit D17): every target of every command, checksums, a keyless signature over them, and
// one release created whole. A verifier finds the files by the same update names.
func TestBinaryRelease_BuildsSignsAndPublishesOnce(t *testing.T) {
	y := string(gorelease.BinaryRelease{Commands: []string{"tool"}}.Workflow().Render())
	for _, tgt := range update.ReleaseTargets {
		if !strings.Contains(y, "-o dist/"+update.AssetName("tool", tgt)+" ./cmd/tool") {
			t.Errorf("missing build of %s", update.AssetName("tool", tgt))
		}
	}
	for _, want := range []string{
		"sha256sum * > " + update.ChecksumsAsset,
		update.CosignInstallerAction,
		"cosign sign-blob --yes --new-bundle-format --bundle dist/" + update.ChecksumsBundleAsset + " dist/" + update.ChecksumsAsset,
		"id-token: write",
		"contents: write",
		`gh release create "${GITHUB_REF_NAME}" dist/*`,
		"secrets.GITHUB_TOKEN",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("release workflow lacks %q:\n%s", want, y)
		}
	}
	if strings.Contains(y, "--clobber") || strings.Contains(y, "release upload") {
		t.Error("a release is created once and never overwritten (immutable releases)")
	}
}

// A private source publishing to a public repository authenticates modules and publishes with the release token.
func TestBinaryRelease_PrivateSourcePublishesElsewhere(t *testing.T) {
	y := string(gorelease.BinaryRelease{Commands: []string{"tool"}, PublishTo: "acme/tool", PrivateModules: true}.Workflow().Render())
	for _, want := range []string{"GOPRIVATE", "insteadOf", "secrets." + gorelease.ReleaseTokenSecret, "--repo acme/tool", "contents: read"} {
		if !strings.Contains(y, want) {
			t.Errorf("release workflow lacks %q:\n%s", want, y)
		}
	}
	if strings.Contains(y, "secrets.GITHUB_TOKEN") {
		t.Error("GITHUB_TOKEN cannot write another repository's release")
	}
}

// A repository that is also an action (owner/repo@v1) moves that tag to each release, and only then.
func TestBinaryRelease_MovesActionTag(t *testing.T) {
	y := string(gorelease.BinaryRelease{Commands: []string{"tool"}, MovesActionTag: "v1"}.Workflow().Render())
	if !strings.Contains(y, `git tag -f v1 "${GITHUB_SHA}"`) || !strings.Contains(y, "git push origin -f v1") {
		t.Errorf("the action tag must follow the release:\n%s", y)
	}
	if strings.Contains(string(gorelease.BinaryRelease{Commands: []string{"tool"}}.Workflow().Render()), "git tag -f") {
		t.Error("no action tag is moved unless MovesActionTag is set")
	}
}
