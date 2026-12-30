package gorelease

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"webtyp.com/deploy"
	gitmod "webtyp.com/git"
	"webtyp.com/lang"
	"webtyp.com/update"
)

// releaseWorkflowPath is where AppReleaseWorkflow lives in the app: its file name is part of the identity the server
// verifies (update.ReleaseOf).
var releaseWorkflowPath = filepath.Join(".github", "workflows", update.ReleaseWorkflowFile)

// CIConfig configures CI.
type CIConfig struct {
	RootDir string
	// Run runs git and gh in dir and returns stdout; nil = the real commands.
	Run func(dir, name string, args ...string) (string, error)
}

// CI implements deploy.CI for a self-hosted app released by its GitHub Actions workflow (Actions, D41): Provision
// writes .github/workflows/release.yml, gopush pushes the tag, and the workflow builds, signs and publishes.
type CI struct {
	rootDir string
	run     func(dir, name string, args ...string) (string, error)
}

var _ deploy.CI = (*CI)(nil)

// NewCI creates a new CI handler.
// Example: ci, err := gorelease.NewCI(gorelease.CIConfig{RootDir: "."})
func NewCI(cfg CIConfig) (*CI, error) {
	if cfg.RootDir == "" {
		return nil, errors.New("gorelease: RootDir is required")
	}
	run := cfg.Run
	if run == nil {
		run = defaultRun
	}
	return &CI{rootDir: cfg.RootDir, run: run}, nil
}

func (c *CI) ID() deploy.CIID { return Actions }

func (c *CI) Check(p deploy.Plan, job deploy.Job) ([]deploy.Missing, error) {
	var missing []deploy.Missing
	want := AppReleaseWorkflow().Render()

	if have, err := os.ReadFile(filepath.Join(c.rootDir, releaseWorkflowPath)); err != nil || !bytes.Equal(have, want) {
		missing = append(missing, deploy.Missing{
			Item: lang.Text("Release workflow"),
			Why:  lang.Text("GitHub builds and signs each version with .github/workflows/release.yml"),
			Fix:  deploy.FixAutomatic,
		})
	} else if committed, err := c.run(c.rootDir, "git", "show", "HEAD:"+filepath.ToSlash(releaseWorkflowPath)); err != nil || committed != string(want) {
		missing = append(missing, deploy.Missing{
			Item:  lang.Text("Release workflow not published"),
			Why:   lang.Text("GitHub only runs the release workflow that the tag contains"),
			Fix:   deploy.FixByPublishing,
			Steps: []lang.Text{lang.Text("Run gopush to publish the release workflow")},
		})
	}

	tags, err := c.run(c.rootDir, "git", "tag", "--points-at", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("git tag: %w", err)
	}
	if strings.TrimSpace(tags) == "" {
		missing = append(missing, missingTag())
	}
	return missing, nil
}

func missingTag() deploy.Missing {
	return deploy.Missing{
		Item:  lang.Text("Git tag on HEAD"),
		Why:   lang.Text("Release requires a version tag pointing to HEAD"),
		Fix:   deploy.FixByPublishing,
		Steps: []lang.Text{lang.Text("Run gopush to commit and tag the new version")},
	}
}

// Provision writes the release workflow; gopush publishes it with the next version.
func (c *CI) Provision(p deploy.Plan, job deploy.Job) error {
	path := filepath.Join(c.rootDir, releaseWorkflowPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, AppReleaseWorkflow().Render(), 0o644)
}

func (c *CI) Secrets(p deploy.Plan) deploy.Destination { return nil }

// Release names the run the pushed tag started: GitHub runs the workflow on the tag push, nothing is triggered here.
func (c *CI) Release(p deploy.Plan) (deploy.Run, error) {
	tag, err := c.headTag()
	if err != nil {
		return deploy.Run{}, err
	}
	url := ""
	if remote, err := c.run(c.rootDir, "git", "config", "--get", "remote.origin.url"); err == nil {
		if repo, err := gitmod.RepoOfGitHubURL(remote); err == nil {
			url = fmt.Sprintf("https://github.com/%s/releases/tag/%s", repo, tag)
		}
	}
	return deploy.Run{ID: tag, URL: url}, nil
}

// Status is the state of the release workflow's run for the tag r.ID.
func (c *CI) Status(r deploy.Run) (deploy.RunState, error) {
	if r.ID == "" {
		return deploy.RunFailed, nil
	}
	out, err := c.run(c.rootDir, "gh", "run", "list", "--workflow", update.ReleaseWorkflowFile, "--branch", r.ID, "--limit", "1", "--json", "status,conclusion")
	if err != nil {
		return 0, err
	}
	var runs []struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	}
	if err := json.Unmarshal([]byte(out), &runs); err != nil {
		return 0, err
	}
	if len(runs) == 0 {
		return deploy.RunQueued, nil // GitHub lists a pushed tag's run a few seconds later
	}
	switch runs[0].Status {
	case "completed":
		if runs[0].Conclusion == "success" {
			return deploy.RunSucceeded, nil
		}
		return deploy.RunFailed, nil
	case "in_progress":
		return deploy.RunInProgress, nil
	default:
		return deploy.RunQueued, nil
	}
}

func (c *CI) headTag() (string, error) {
	tags, err := c.run(c.rootDir, "git", "tag", "--points-at", "HEAD")
	if err != nil {
		return "", err
	}
	tag := strings.TrimSpace(strings.Split(strings.TrimSpace(tags), "\n")[0])
	if tag == "" {
		return "", ErrTagNotAtHead
	}
	return tag, nil
}

func defaultRun(dir, name string, args ...string) (string, error) {
	var out, stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %w", strings.TrimSpace(stderr.String()), err)
	}
	return out.String(), nil
}
