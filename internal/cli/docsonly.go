package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// docsOnlyCommand answers, for the files a change touches (one repository-relative path a line
// on standard input), whether every one is documentation as actionsqaci.docsOnlyPush defines it:
// the project record's docsOnly section read with record.DocsOnly.IsDocumentation. The answer is
// a line for $GITHUB_OUTPUT, docs-only=true or docs-only=false, so the first job of a workflow
// can let the others skip a docs-only change. A change of no files is not a docs-only change:
// a gate that cannot tell runs everything.
func docsOnlyCommand(env Env, args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		return usageError(stderr, "docs-only takes no arguments; it reads the changed files from standard input, one a line")
	}
	if env.Stdin == nil {
		return fault(stderr, errors.New("docs-only has no standard input to read"))
	}

	rec, code := validateRecord(env, stderr)
	if code != ExitOK {
		return code
	}
	var docs record.DocsOnly
	if rec != nil {
		docs = rec.DocsOnly
	}

	answer, err := onlyDocumentation(docs, env.Stdin)
	if err != nil {
		return fault(stderr, fmt.Errorf("cannot read the changed files: %w", err))
	}
	if _, err := fmt.Fprintf(stdout, "docs-only=%t\n", answer); err != nil {
		return fault(stderr, fmt.Errorf("cannot write output: %w", err))
	}

	return ExitOK
}

// onlyDocumentation says whether the paths read, blank lines aside, are at least one and all
// documentation.
func onlyDocumentation(docs record.DocsOnly, changed io.Reader) (bool, error) {
	lines := bufio.NewScanner(changed)
	lines.Buffer(make([]byte, 0, 64*1024), 1<<20)
	seen := false
	for lines.Scan() {
		p := strings.TrimSuffix(lines.Text(), "\r")
		if p == "" {
			continue
		}
		if !docs.IsDocumentation(p) {
			return false, drain(lines)
		}
		seen = true
	}

	return seen, lines.Err()
}

// drain reads the rest of the input, so the command writing it is not cut off by a closed pipe,
// and reports a read that failed.
func drain(lines *bufio.Scanner) error {
	for lines.Scan() {
		continue
	}

	return lines.Err()
}
