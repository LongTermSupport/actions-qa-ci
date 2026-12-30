package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// scopeCommand is the scope gate's decision: given the event and refs GitHub names and the files
// the change touches (one repository-relative path a line on standard input), it prints the
// scope, docs, changed or full, and for a full run the named trigger that fired, as two lines
// for $GITHUB_OUTPUT. The project record decides both: docsOnly says what documentation is,
// fullRun which triggers the project uses (record.Record.ScopeOf).
func scopeCommand(env Env, args []string, stdout, stderr io.Writer) int {
	change, problem := scopeFlags(args)
	if problem != "" {
		return usageError(stderr, problem)
	}
	if env.Stdin == nil {
		return fault(stderr, errors.New("scope has no standard input to read"))
	}

	rec, code := validateRecord(env, stderr)
	if code != ExitOK {
		return code
	}
	if rec == nil {
		rec = &record.Record{}
	}

	files, err := changedFiles(env.Stdin)
	if err != nil {
		return fault(stderr, fmt.Errorf("cannot read the changed files: %w", err))
	}
	change.Files = files
	scope, trigger := rec.ScopeOf(change)
	if _, err := fmt.Fprintf(stdout, "scope=%s\nfull-trigger=%s\n", scope, trigger); err != nil {
		return fault(stderr, fmt.Errorf("cannot write output: %w", err))
	}

	return ExitOK
}

// scopeFlags reads `--event E [--ref R] [--head-ref H] [--title T]`, each given once; the event is required.
func scopeFlags(args []string) (record.Change, string) {
	var change record.Change
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		flag := args[i]
		var target *string
		switch flag {
		case "--event":
			target = &change.Event
		case "--ref":
			target = &change.Ref
		case "--head-ref":
			target = &change.HeadRef
		case "--title":
			target = &change.Title
		default:
			return change, fmt.Sprintf("unknown flag or argument %q for scope; it reads the changed files from standard input, one a line", flag)
		}
		if i+1 >= len(args) {
			return change, flag + " needs a value"
		}
		if seen[flag] {
			return change, flag + " is given once"
		}
		seen[flag] = true
		*target = args[i+1]
	}
	if change.Event == "" {
		return change, "scope needs --event, the event that started the run (github.event_name)"
	}

	return change, ""
}

// changedFiles are the paths read, one a line, blank lines aside. git writes a name with an
// unusual byte in double quotes, escaped as in C, so a line that opens a quote is unquoted; one
// that cannot be is an error, as the change it names is then unknown.
func changedFiles(changed io.Reader) ([]string, error) {
	lines := bufio.NewScanner(changed)
	lines.Buffer(make([]byte, 0, 64*1024), 1<<20)
	var files []string
	for lines.Scan() {
		p := strings.TrimSuffix(lines.Text(), "\r")
		if strings.HasPrefix(p, `"`) {
			name, err := strconv.Unquote(p)
			if err != nil {
				return nil, fmt.Errorf("the line %q opens a quote and is not a quoted file name: %w", p, err)
			}
			p = name
		}
		if p != "" {
			files = append(files, p)
		}
	}

	return files, lines.Err()
}
