package actionlint

import upstream "github.com/rhysd/actionlint"

// declaredByUpstream names the properties below that the compiled-in actionlint already declares,
// which a test holds to none.
var declaredByUpstream = declareJobWorkflowProperties()

// declareJobWorkflowProperties adds to actionlint's type of the job context the properties that
// name the workflow file defining the job. GitHub documents them as strings and this release of
// actionlint predates them, so without this it refuses them.
// https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#job-context
func declareJobWorkflowProperties() []string {
	job, ok := upstream.BuiltinGlobalVariableTypes["job"].(*upstream.ObjectType)
	if !ok {
		// Nothing is declared, so actionlint goes on refusing the properties and the tests of
		// them fail.
		return nil
	}

	var already []string
	for _, name := range []string{"workflow_ref", "workflow_sha", "workflow_repository", "workflow_file_path"} {
		if _, declared := job.Props[name]; declared {
			already = append(already, name)
		}
		job.Props[name] = upstream.StringType{}
	}

	return already
}
