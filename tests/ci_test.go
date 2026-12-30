package gorelease_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"webtyp.com/deploy"
	"webtyp.com/gorelease"
	"webtyp.com/update"
)

// fakeCmds answers git and gh by "name firstArg"; committed is what HEAD holds at the release workflow's path.
type fakeCmds struct {
	tag, committed, runs string
}

func (f fakeCmds) run(dir, name string, args ...string) (string, error) {
	switch name + " " + args[0] {
	case "git tag":
		return f.tag, nil
	case "git show":
		return f.committed, nil
	case "git config":
		return "git@github.com:acme/shop.git\n", nil
	case "gh run":
		return f.runs, nil
	}
	return "", nil
}

func TestCI_Validation(t *testing.T) {
	if _, err := gorelease.NewCI(gorelease.CIConfig{}); err == nil {
		t.Fatal("expected error on empty RootDir")
	}
}

// D41: the app needs no key and no image permission on the developer's machine, only its release workflow:
// Provision writes it, gopush publishes it, and a tag on HEAD starts it on GitHub.
func TestCI_CheckProvisionsTheReleaseWorkflow(t *testing.T) {
	root := t.TempDir()
	ci, _ := gorelease.NewCI(gorelease.CIConfig{RootDir: root, Run: fakeCmds{}.run})
	missing, err := ci.Check(deploy.Plan{}, deploy.Job{})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 2 || missing[0].Item != "Release workflow" || missing[0].Fix != deploy.FixAutomatic || missing[1].Item != "Git tag on HEAD" {
		t.Fatalf("want the workflow (automatic) and the tag (manual), got %+v", missing)
	}
	if err := ci.Provision(deploy.Plan{}, deploy.Job{}); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(root, ".github", "workflows", update.ReleaseWorkflowFile))
	if err != nil || string(written) != string(gorelease.AppReleaseWorkflow().Render()) {
		t.Fatalf("release workflow not written: %v", err)
	}

	missing, _ = ci.Check(deploy.Plan{}, deploy.Job{})
	if len(missing) != 2 || missing[0].Item != "Release workflow not published" || missing[0].Fix != deploy.FixByPublishing || missing[1].Fix != deploy.FixByPublishing {
		t.Fatalf("written but not committed must ask for gopush, got %+v", missing)
	}

	published, _ := gorelease.NewCI(gorelease.CIConfig{RootDir: root, Run: fakeCmds{tag: "v1.0.0\n", committed: string(written)}.run})
	if missing, _ = published.Check(deploy.Plan{}, deploy.Job{}); len(missing) != 0 {
		t.Fatalf("want nothing missing, got %+v", missing)
	}
	run, err := published.Release(deploy.Plan{})
	if err != nil || run.ID != "v1.0.0" || run.URL != "https://github.com/acme/shop/releases/tag/v1.0.0" {
		t.Fatalf("got %+v %v", run, err)
	}
}

func TestCI_StatusFollowsTheTagRun(t *testing.T) {
	cases := map[string]deploy.RunState{
		`[]`: deploy.RunQueued,
		`[{"status":"in_progress","conclusion":""}]`:      deploy.RunInProgress,
		`[{"status":"completed","conclusion":"success"}]`: deploy.RunSucceeded,
		`[{"status":"completed","conclusion":"failure"}]`: deploy.RunFailed,
	}
	for runs, want := range cases {
		ci, _ := gorelease.NewCI(gorelease.CIConfig{RootDir: ".", Run: fakeCmds{runs: runs}.run})
		if got, err := ci.Status(deploy.Run{ID: "v1.0.0"}); err != nil || got != want {
			t.Errorf("%s: got %v %v, want %v", runs, got, err, want)
		}
	}
}

// The app's release workflow builds with the gorelease its go.mod pins, pushes with its own token and signs keyless
// with the same recipe as every binary.
func TestAppReleaseWorkflow_BuildsInsideTheSignedRecipe(t *testing.T) {
	y := string(gorelease.AppReleaseWorkflow().Render())
	for _, want := range []string{
		`go run webtyp.com/gorelease/cmd/gorelease app "${GITHUB_REF_NAME}" dist`,
		"GITHUB_TOKEN: '${{ secrets.GITHUB_TOKEN }}'",
		"packages: write",
		"id-token: write",
		"cosign sign-blob --yes --new-bundle-format --bundle dist/" + update.ChecksumsBundleAsset,
		`gh release create "${GITHUB_REF_NAME}" dist/*`,
	} {
		if !strings.Contains(y, want) {
			t.Errorf("app release workflow lacks %q:\n%s", want, y)
		}
	}
}
