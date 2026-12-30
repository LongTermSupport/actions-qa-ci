package firstparty

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// maxCallDepth bounds a chain of workflow calls; GitHub allows ten.
const maxCallDepth = 10

// inputReference matches a value that is one input and nothing else.
var inputReference = regexp.MustCompile(`^\$\{\{\s*inputs\.([A-Za-z_][A-Za-z0-9_-]*)\s*\}\}$`)

// calledJob is one step-running job of a called workflow, judged over every way one call runs it.
type calledJob struct {
	// via names the jobs of called workflows the call passed through, so that two calls of one
	// file are judged apart.
	via          string
	file, id     string
	counted, arm bool
	readable     bool
	// mayBeExcluded says an unread exclude may drop the combination that would run on arm64.
	mayBeExcluded bool
}

// calledJobs are the step-running jobs a job calls in this repository, through any chain of
// calls, judged with the inputs each call gives them. Only a workflow that nothing but a call
// starts is read, any other being judged as a workflow of its own. A call to another repository,
// and to a file that is not there, gives none. chain is the files already being read.
func calledJobs(job *yaml.Node, chain []string) ([]calledJob, error) {
	file, local := localWorkflow(job)
	if !local || slices.Contains(chain, file) || len(chain) >= maxCallDepth {
		return nil, nil
	}
	top, err := readWorkflow(file)
	if errors.Is(err, fs.ErrNotExist) {
		// actionsqaci.actionlint.workflow-call reports the missing file.
		return nil, nil
	}
	if err != nil || top == nil {
		return nil, err
	}
	on := triggers(top)
	call, called := on["workflow_call"]
	_, jobs := entry(top, "jobs")
	if !called || len(on) != 1 || jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil
	}

	var merged []calledJob
	add := func(one calledJob) {
		for i := range merged {
			if merged[i].via == one.via && merged[i].file == one.file && merged[i].id == one.id {
				merged[i].counted = merged[i].counted || one.counted
				merged[i].arm = merged[i].arm || one.arm
				merged[i].readable = merged[i].readable && one.readable
				merged[i].mayBeExcluded = merged[i].mayBeExcluded || one.mayBeExcluded

				return
			}
		}
		merged = append(merged, one)
	}

	expanded := matrixLegs(job)
	combinations := expanded.combinations
	if len(combinations) == 0 && !expanded.includesKnown {
		// The matrix is an include that is an expression: the call runs, with values not known.
		combinations = []leg{{}}
	}
	for _, l := range combinations {
		// A call an unread exclude may drop proves nothing about arm64.
		_, maybe := l[maybeExcluded]
		addAs := func(one calledJob) {
			if maybe && one.arm {
				one.counted, one.arm, one.mayBeExcluded = false, false, true
			}
			add(one)
		}
		values := inputValues(call.config, job, l)
		copies := map[*yaml.Node]*yaml.Node{}
		for i := 0; i+1 < len(jobs.Content); i += 2 {
			body := withInputs(jobs.Content[i+1], values, copies)
			switch {
			case written(body, "uses"):
				inner, err := calledJobs(body, append(slices.Clone(chain), file))
				if err != nil {
					return nil, err
				}
				for _, one := range inner {
					one.via = jobs.Content[i].Value + "/" + one.via
					addAs(one)
				}
			case runsCode(body):
				one := judgeJob(body)
				one.file, one.id = file, jobs.Content[i].Value
				addAs(one)
			}
		}
	}
	if !expanded.includesKnown {
		for i := range merged {
			merged[i].readable = false
		}
	}

	return merged, nil
}

// localWorkflow is the workflow file of this repository a job calls, written ./path or $/path.
func localWorkflow(job *yaml.Node) (string, bool) {
	_, uses := entry(job, "uses")
	if uses == nil || uses.Kind != yaml.ScalarNode {
		return "", false
	}
	for _, prefix := range []string{"./", "$/"} {
		if file, ok := strings.CutPrefix(uses.Value, prefix); ok && path.Dir(file) == ".github/workflows" {
			return file, true
		}
	}

	return "", false
}

// inputValues are the inputs a called workflow declares, as one combination of the calling job's
// matrix gives them: what the call passes, or else the default, or else what GitHub gives for its
// type (emptyInputs). An input declared a string is one, however its value is written. An input whose value is an expression that is not a matrix value of the call is left
// out, so what refers to it stays unread. Input names are compared without regard to case, and
// the values are keyed in lower case.
func inputValues(config, job *yaml.Node, l leg) map[string]*yaml.Node {
	_, declared := entry(config, "inputs")
	_, with := entry(job, "with")
	passed := map[string]*yaml.Node{}
	if with != nil && with.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(with.Content); i += 2 {
			passed[strings.ToLower(with.Content[i].Value)] = resolve(with.Content[i+1])
		}
	}
	values := map[string]*yaml.Node{}
	if declared == nil || declared.Kind != yaml.MappingNode {
		return values
	}
	for i := 0; i+1 < len(declared.Content); i += 2 {
		name := strings.ToLower(declared.Content[i].Value)
		kind := ""
		if _, declaredType := entry(declared.Content[i+1], "type"); declaredType != nil {
			kind = declaredType.Value
		}
		value, given := passed[name]
		if !given {
			_, value = entry(declared.Content[i+1], "default")
			if empty, typed := emptyInputs[kind]; value == nil && typed {
				value = &empty
			}
		}
		if value != nil && value.Kind == yaml.ScalarNode && strings.Contains(value.Value, "${{") {
			reference := matrixPath(value.Value)
			if reference == nil {
				continue
			}
			value = l.lookup(reference)
		}
		if value == nil || (value.Kind == yaml.ScalarNode && strings.Contains(value.Value, "${{")) {
			continue
		}
		if typed, ok := asDeclared(value, kind); ok {
			values[name] = typed
		}
	}

	return values
}

// asDeclared is a value as an input of the declared type holds it. The second result is false
// for a boolean or a number written as something else: GitHub does not run such a call, and a
// guess at what the value means could pass a job that never runs on arm64. A string is one
// however it is written.
func asDeclared(value *yaml.Node, kind string) (*yaml.Node, bool) {
	if _, typed := emptyInputs[kind]; !typed {
		return value, true
	}
	if value.Kind != yaml.ScalarNode {
		return nil, false
	}
	switch tag := value.ShortTag(); kind {
	case "boolean":
		return value, tag == "!!bool"
	case "number":
		return value, tag == "!!int" || tag == "!!float"
	}
	text := *value
	if text.ShortTag() == "!!null" {
		text.Value = ""
	}
	text.Tag, text.Style = "!!str", yaml.DoubleQuotedStyle

	return &text, true
}

// emptyInputs is what GitHub gives an input that is not passed and has no default, by its type.
var emptyInputs = map[string]yaml.Node{
	"boolean": {Kind: yaml.ScalarNode, Tag: "!!bool", Value: "false"},
	"number":  {Kind: yaml.ScalarNode, Tag: "!!int", Value: "0"},
	"string":  {Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: ""},
}

// withInputs is a node with every value that is one known input, or a fromJSON over known inputs
// (fromJSONOfInputs), replaced by what it stands for.
// copies holds what has been copied, so that an anchor used many times, or within itself, is
// copied once.
func withInputs(node *yaml.Node, values map[string]*yaml.Node, copies map[*yaml.Node]*yaml.Node) *yaml.Node {
	node = resolve(node)
	if node.Kind == yaml.ScalarNode {
		if reference := inputReference.FindStringSubmatch(strings.TrimSpace(node.Value)); reference != nil {
			if value, known := values[strings.ToLower(reference[1])]; known {
				return value
			}
		}
		if value, known := fromJSONOfInputs(node.Value, values); known {
			return value
		}

		return node
	}
	if done, ok := copies[node]; ok {
		return done
	}
	clone := *node
	clone.Content = make([]*yaml.Node, len(node.Content))
	copies[node] = &clone
	for i, child := range node.Content {
		clone.Content[i] = withInputs(child, values, copies)
	}

	return &clone
}
