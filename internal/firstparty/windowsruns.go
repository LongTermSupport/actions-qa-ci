package firstparty

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// PowerShellRunLines are the lines of the run: keys of a workflow whose script is certainly run by
// PowerShell by default: no shell is named for the step, its job or the workflow, and every
// combination of the job's matrix runs on a runner labelled Windows. A line that any other step
// shares is left out, as is every line of a file that cannot be read as a workflow.
func PowerShellRunLines(data []byte) map[int]bool {
	lines, others := map[int]bool{}, map[int]bool{}
	var document yaml.Node
	if yaml.Unmarshal(data, &document) != nil || len(document.Content) == 0 {
		return lines
	}
	top := resolve(document.Content[0])
	jobsKey, jobs := entry(top, "jobs")
	if jobsKey == nil || jobs.Kind != yaml.MappingNode {
		return lines
	}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		job := resolve(jobs.Content[i+1])
		windows := !namesShell(top) && !namesShell(job) && everyLegOnWindows(job)
		stepsKey, steps := entry(job, "steps")
		if stepsKey == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			run, script := entry(step, "run")
			if run == nil || script == nil {
				continue
			}
			if windows && !written(step, "shell") {
				lines[run.Line] = true
			} else {
				others[run.Line] = true
			}
		}
	}
	for line := range others {
		delete(lines, line)
	}

	return lines
}

// namesShell says whether a workflow or a job states a default shell for its run: steps.
func namesShell(node *yaml.Node) bool {
	defaultsKey, defaults := entry(node, "defaults")
	if defaultsKey == nil {
		return false
	}
	runKey, run := entry(defaults, "run")

	return runKey != nil && written(run, "shell")
}

// everyLegOnWindows says whether every combination a job runs as is known and runs on a runner
// with a Windows label.
func everyLegOnWindows(job *yaml.Node) bool {
	runsOnKey, runsOn := entry(job, "runs-on")
	expanded := matrixLegs(job)
	if runsOnKey == nil || !expanded.includesKnown || len(expanded.combinations) == 0 {
		return false
	}

	for _, l := range expanded.combinations {
		value := runsOn
		if value.Kind == yaml.ScalarNode && strings.Contains(value.Value, "${{") {
			path := matrixPath(value.Value)
			if path == nil {
				return false
			}
			if value = l.lookup(path); value == nil {
				return false
			}
		}
		labels, readable := runnerLabels(value, l)
		if !readable || !slices.ContainsFunc(labels, windowsLabel) {
			return false
		}
	}

	return true
}

// windowsLabel says whether a runner label names Windows, as actionlint reads one.
func windowsLabel(label string) bool {
	lower := strings.ToLower(strings.TrimSpace(label))

	return lower == "windows" || strings.HasPrefix(lower, "windows-")
}
