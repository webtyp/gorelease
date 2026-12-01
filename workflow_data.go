package gorelease

import (
	"webtyp.com/ghaction"
)

// ReleaseWorkflow is gorelease's own release: the one binary recipe every webtyp repository follows (BinaryRelease).
func ReleaseWorkflow() ghaction.Workflow {
	return BinaryRelease{Commands: []string{"gorelease"}}.Workflow()
}

// TestWorkflow returns the typed test workflow (PR guard, read-only).
func TestWorkflow() ghaction.Workflow {
	return ghaction.Workflow{
		Name: "Test",
		On: ghaction.On{
			Push:        &ghaction.Push{Branches: []string{"main"}},
			PullRequest: &ghaction.PullRequest{},
		},
		Jobs: map[string]ghaction.Job{
			"test": {
				RunsOn: ghaction.DefaultRunsOn,
				Steps: []ghaction.WorkflowStep{
					ghaction.CheckoutStep(),
					ghaction.SetupGoStep(),
					ghaction.GoVetStep(),
					ghaction.GoTestStep(),
				},
			},
		},
	}
}
