package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LongTermSupport/actions-qa-ci/internal/check"
	"github.com/LongTermSupport/actions-qa-ci/internal/exceptions"
	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/output"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// checkCommand runs the lanes over the files the project has, or over the files it is given,
// and prints what they found. The record is judged first: a record that is wrong means nothing
// is analysed. A run that cannot cover every file it should has no verdict and says so.
func checkCommand(env Env, args []string, stdout, stderr io.Writer) int {
	arguments, problem := parseCheckArguments(args)
	if problem != "" {
		return usageError(stderr, problem)
	}
	if arguments.file == "" {
		return runCheck(env, arguments, stdout, stderr)
	}

	return checkOneFile(env, arguments, stdout, stderr)
}

// checkOneFile is `check --file`: the run is made from the root of the repository that holds
// the file, so that repository's record and tool configuration apply and the file is reported
// by its path in it, and the working directory is put back afterwards.
func checkOneFile(env Env, arguments checkArguments, stdout, stderr io.Writer) int {
	back, err := os.Getwd()
	if err != nil {
		return fault(stderr, fmt.Errorf("cannot find the working directory: %w", err))
	}
	root, file, problem := enclosingRepository(arguments.file)
	if problem != "" {
		return refusal(stderr, problem)
	}
	if err := os.Chdir(root); err != nil {
		return fault(stderr, fmt.Errorf("cannot enter the repository %s: %w", root, err))
	}
	arguments.files = []string{file}
	code := runCheck(env, arguments, stdout, stderr)
	if err := os.Chdir(back); err != nil {
		return fault(stderr, fmt.Errorf("cannot return to the working directory %s: %w", back, err))
	}

	return code
}

// enclosingRepository is the root of the nearest repository holding the file, found by walking
// up from the file to a directory with a .git entry (a directory, or the file a worktree or
// submodule has), and the file's path with its links resolved. The third result says why the
// file cannot be checked.
func enclosingRepository(typed string) (string, string, string) {
	absolute, err := filepath.Abs(typed)
	if err != nil {
		return "", "", fmt.Sprintf("cannot use --file %s: %v", typed, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", fmt.Sprintf("cannot use --file %s: %v", typed, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", "", fmt.Sprintf("cannot use --file %s: %v", typed, err)
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Sprintf("--file %s is not a file", typed)
	}

	for dir := filepath.Dir(resolved); ; dir = filepath.Dir(dir) {
		marker, err := os.Lstat(filepath.Join(dir, ".git"))
		switch {
		case err == nil && (marker.IsDir() || marker.Mode().IsRegular()):
			return dir, resolved, ""
		case err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR):
			return "", "", fmt.Sprintf("cannot look for the repository of --file %s: %v", typed, err)
		}
		if filepath.Dir(dir) == dir {
			return "", "", fmt.Sprintf("--file %s is in no repository: no .git in its directory or any above it", typed)
		}
	}
}

// runCheck is the check run from the repository root.
func runCheck(env Env, arguments checkArguments, stdout, stderr io.Writer) int {
	format, problem := checkFormat(env, arguments)
	if problem != "" {
		return usageError(stderr, problem)
	}

	available := env.Lanes
	if arguments.online {
		online, code := onlineLane(env, stderr)
		if code != ExitOK {
			return code
		}
		available = append(slices.Clone(env.Lanes), online...)
	} else if slices.Contains(arguments.lanes, onlineLaneName) || slices.Contains(arguments.lanes, armProtectionLaneName) {
		return refusal(stderr, "the lanes "+onlineLaneName+" and "+armProtectionLaneName+" compare with the real branch protection and need --online")
	}

	lanes, problem := chooseLanes(available, arguments.lanes)
	if problem != "" {
		return refusal(stderr, problem)
	}

	if _, err := os.Stat(".git"); err != nil {
		return refusal(stderr, fmt.Sprintf("the working directory must be the repository root, which holds .git: %v", err))
	}

	rec, code := validateRecord(env, stderr)
	if code != ExitOK {
		return code
	}

	included, code := includedFiles(rec, stderr)
	if code != ExitOK {
		return code
	}
	lanes = check.Widen(lanes, included)

	files, code := filesToCheck(lanes, arguments.files, stderr)
	if code != ExitOK {
		return code
	}
	if len(arguments.files) == 0 {
		files = append(files, included.Files()...)
	}

	run := check.RunProject
	if len(arguments.files) > 0 {
		run = check.Run
	}
	found, err := run(isolate(env.Isolation, lanes), files)
	var ended *check.NoVerdictError
	var incomplete *check.Incomplete
	if errors.As(err, &incomplete) && !errors.Is(err, record.ErrInvalid) {
		// Whatever becomes of this, the run keeps the exit of its failure, below.
		if problem := printIncomplete(env, rec, format, found, stdout, stderr); problem != nil {
			if _, writeErr := fmt.Fprintf(stderr, "actions-qa: the findings of the incomplete run cannot be printed: %s\n", finding.Escape(problem.Error())); writeErr != nil {
				return ExitToolchainFault
			}
		}
	}
	if errors.Is(err, record.ErrInvalid) {
		return refuseInvalid(stderr, err)
	}
	if errors.As(err, &ended) || errors.Is(err, check.ErrNotAnalysable) {
		return noVerdict(stderr, err)
	}
	if err != nil {
		return fault(stderr, err)
	}
	for _, f := range found {
		if _, known := env.Registry.Lookup(f.ID); !known {
			return fault(stderr, fmt.Errorf("a lane reported a finding for %s, which this build has no rule for", f.ID))
		}
		if err := f.Validate(); err != nil {
			return fault(stderr, fmt.Errorf("a lane reported a finding that cannot be reported: %w", err))
		}
	}

	if rec != nil {
		applied, err := exceptions.Apply(rec, found, readRepositoryFile)
		if err != nil {
			return fault(stderr, err)
		}
		found = applied.Findings
		if fullRun(arguments) {
			found = append(found, exceptions.Stale(rec, judgeable(rec, applied.Matched, arguments.online, env.Version))...)
			found = append(found, exceptions.StaleJobs(rec, applied.Idle)...)
		}
	}

	if arguments.sarif != "" {
		if err := writeSARIF(env, arguments.sarif, found, stderr); err != nil {
			return fault(stderr, err)
		}
	}
	if err := output.Write(stdout, format, found); err != nil {
		return fault(stderr, fmt.Errorf("cannot write output: %w", err))
	}
	if fullRun(arguments) && !arguments.online {
		if err := noteOffline(rec, stderr); err != nil {
			return fault(stderr, fmt.Errorf("cannot write output: %w", err))
		}
	}
	if slices.Contains(files, record.Path) && slices.ContainsFunc(lanes, func(l check.Lane) bool { return l.Name == versionPinLaneName }) {
		if err := noteUncompared(rec, env.Version, stderr); err != nil {
			return fault(stderr, fmt.Errorf("cannot write output: %w", err))
		}
	}
	if len(arguments.files) == 0 {
		if err := noteUnanalysed(check.Widen(env.Lanes, included), files, stderr); err != nil {
			return fault(stderr, fmt.Errorf("cannot write output: %w", err))
		}
	}
	if hasUnexcepted(found) {
		return ExitFindings
	}

	return ExitOK
}

// incompleteMark is the first line of standard output of a run in which a lane failed, in every
// format a person reads; the JSON format stays a list and is marked on standard error only.
const incompleteMark = "INCOMPLETE RUN: a lane failed, so there may be more findings than these\n"

// printIncomplete prints what the lanes that ran found, marked as not all there is. It prints
// nothing when there is nothing left to act on, since "0 findings" would read as a verdict. No
// exception is judged stale and no SARIF file is written: both speak for a whole run.
func printIncomplete(env Env, rec *record.Record, format output.Format, found []finding.Finding, stdout, stderr io.Writer) error {
	for _, f := range found {
		if _, known := env.Registry.Lookup(f.ID); !known {
			return fmt.Errorf("a lane reported a finding for %s, which this build has no rule for", f.ID)
		}
		if err := f.Validate(); err != nil {
			return fmt.Errorf("a lane reported a finding that cannot be reported: %w", err)
		}
	}
	if rec != nil {
		applied, err := exceptions.Apply(rec, found, readRepositoryFile)
		if err != nil {
			return err
		}
		found = applied.Findings
	}
	if !hasUnexcepted(found) {
		return nil
	}

	if _, err := io.WriteString(stderr, "actions-qa: incomplete run: a lane failed; the findings listed are only those of what did run\n"); err != nil {
		return err
	}
	if format != output.JSON {
		if _, err := io.WriteString(stdout, incompleteMark); err != nil {
			return err
		}
	}

	return output.Write(stdout, format, found)
}

type checkArguments struct {
	lanes  []string
	format string
	sarif  string
	online bool
	files  []string
	// file is the one file `--file` names, as typed; the run is then made from its repository.
	file string
}

// parseCheckArguments reads `[-t lane[,lane…]]… [--format F] [--sarif file] [--online]
// ([--] [path…] | --file path)`.
func parseCheckArguments(args []string) (checkArguments, string) {
	parsed, problem := parseCheckFlags(args)
	switch {
	case problem != "":
		return checkArguments{}, problem
	case parsed.file != "" && len(parsed.files) > 0:
		return checkArguments{}, "--file names the one file to check and takes no other path"
	case parsed.file != "" && parsed.online:
		return checkArguments{}, "--file checks one file and cannot be given with --online, which compares the whole project"
	}

	return parsed, ""
}

func parseCheckFlags(args []string) (checkArguments, string) {
	var parsed checkArguments

	for len(args) > 0 {
		switch {
		case args[0] == "--":
			parsed.files = append(parsed.files, args[1:]...)

			return parsed, ""
		case args[0] == "--file":
			if len(args) < 2 || args[1] == "" {
				return checkArguments{}, "--file needs the path of the file to check"
			}
			if parsed.file != "" {
				return checkArguments{}, "--file is given once"
			}
			parsed.file = args[1]
			args = args[2:]
		case args[0] == "-t":
			if len(args) < 2 {
				return checkArguments{}, "-t needs a lane name"
			}
			for _, name := range strings.Split(args[1], ",") {
				if strings.TrimSpace(name) == "" {
					return checkArguments{}, fmt.Sprintf("-t %q names a lane that is empty", args[1])
				}
				parsed.lanes = append(parsed.lanes, name)
			}
			args = args[2:]
		case args[0] == "--format":
			if len(args) < 2 {
				return checkArguments{}, "--format needs a value"
			}
			parsed.format = args[1]
			args = args[2:]
		case args[0] == "--online":
			parsed.online = true
			args = args[1:]
		case args[0] == "--sarif":
			if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
				return checkArguments{}, "--sarif needs the file to write (a name that starts with - is written ./-name)"
			}
			if parsed.sarif != "" {
				return checkArguments{}, "--sarif is given once"
			}
			parsed.sarif = args[1]
			args = args[2:]
		case strings.HasPrefix(args[0], "-"):
			return checkArguments{}, fmt.Sprintf("unknown flag %q for check", args[0])
		default:
			parsed.files = append(parsed.files, args[0])
			args = args[1:]
		}
	}

	return parsed, ""
}

// checkFormat is the format asked for, or else the one the environment names, or else agent.
func checkFormat(env Env, arguments checkArguments) (output.Format, string) {
	switch {
	case arguments.format != "":
		format, err := output.ParseFormat(arguments.format)
		if err != nil {
			return "", err.Error()
		}

		return format, ""
	case env.DefaultFormat != "":
		format, err := output.ParseFormat(env.DefaultFormat)
		if err != nil {
			return "", "the default output format is wrong: " + err.Error()
		}

		return format, ""
	}

	return output.Agent, ""
}

// chooseLanes is the lanes asked for by name, in the order the build lists them, or all of
// them when none is named. The second result says why a name cannot be used.
func chooseLanes(all []check.Lane, wanted []string) ([]check.Lane, string) {
	if len(wanted) == 0 {
		return all, ""
	}

	names := make([]string, 0, len(all))
	for _, lane := range all {
		names = append(names, lane.Name)
	}
	for _, name := range wanted {
		if !slices.Contains(names, name) {
			return nil, fmt.Sprintf("there is no lane %q; the lanes are %s", name, strings.Join(names, ", "))
		}
	}

	chosen := make([]check.Lane, 0, len(wanted))
	for _, lane := range all {
		if slices.Contains(wanted, lane.Name) {
			chosen = append(chosen, lane)
		}
	}

	return chosen, ""
}

// fullRun says whether the run is every lane over every file the project has, the only kind
// against which an exception can be called stale.
func fullRun(arguments checkArguments) bool {
	return len(arguments.lanes) == 0 && len(arguments.files) == 0
}

// readRepositoryFile reads a file of the repository by its repository-relative path.
func readRepositoryFile(path string) ([]byte, error) {
	return os.ReadFile(filepath.FromSlash(path))
}

// validateRecord loads the project record if there is one, so that a mistake in it stops the
// run before anything is analysed. It returns the record, or nil when the project has none.
func validateRecord(env Env, stderr io.Writer) (*record.Record, int) {
	// The record has one name. A copy under another extension would be read by nothing, and a
	// project with one would look like a project with no record.
	if _, err := os.Lstat(".github/actions-qa-ci.yaml"); err == nil {
		return nil, refusal(stderr, fmt.Sprintf("found .github/actions-qa-ci.yaml; the project record is %s", record.Path))
	}

	info, err := os.Lstat(record.Path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, ExitOK
	case errors.Is(err, syscall.ENOTDIR):
		// .github is not a directory: the same fault Discover reports for it.
		return nil, noVerdict(stderr, fmt.Errorf("cannot look for the project record: %w", err))
	case err != nil:
		// A project record that cannot be looked at is a file that cannot be read, like every
		// other one the default set holds: there is no verdict.
		return nil, noVerdict(stderr, fmt.Errorf("cannot look for the project record: %w", err))
	case !info.Mode().IsRegular():
		return nil, noVerdict(stderr, fmt.Errorf("cannot analyse %s: it is not a regular file", record.Path))
	}

	path, problem, err := repositoryPath(record.Path)
	if err != nil {
		return nil, fault(stderr, err)
	}
	if problem != "" {
		return nil, noVerdict(stderr, errors.New(problem))
	}

	known := func(id string) bool {
		_, ok := env.Registry.Lookup(id)

		return ok
	}
	rec, err := record.Load(path, known)
	if errors.Is(err, record.ErrInvalid) {
		return nil, refuseInvalid(stderr, err)
	}
	if err != nil {
		return nil, fault(stderr, err)
	}

	return rec, ExitOK
}

// filesToCheck is the files named on the command line, each of which some chosen lane must
// analyse, or else the default set. The code is ExitOK when there are files to give the lanes.
func filesToCheck(lanes []check.Lane, named []string, stderr io.Writer) ([]string, int) {
	if len(named) == 0 {
		files, err := check.Discover(os.DirFS("."))
		if err != nil {
			return nil, noVerdict(stderr, err)
		}

		return files, ExitOK
	}

	files := make([]string, 0, len(named))
	for _, typed := range named {
		path, problem, err := repositoryPath(typed)
		if err != nil {
			return nil, fault(stderr, err)
		}
		if problem != "" {
			return nil, refusal(stderr, problem)
		}
		if len(check.Selecting(lanes, path)) == 0 {
			return nil, refusal(stderr, fmt.Sprintf("no lane analyses %s", typed))
		}
		files = append(files, path)
	}

	return files, ExitOK
}

// noteUnanalysed names, on the diagnostic stream, the files of the default set that no lane of
// this build lints, and those of which only the shell is checked, so a clean result is not read
// as covering them. A lane that only guards against suppression does not lint; a tool's
// configuration file is not linted either, it is forbidden, and the lane that forbids it covers
// it.
func noteUnanalysed(lanes []check.Lane, files []string, stderr io.Writer) error {
	var skipped, partial []string
	for _, file := range files {
		if check.IsNativeSuppressionConfig(file) {
			continue
		}
		selecting := check.Selecting(lanes, file)
		switch {
		case slices.ContainsFunc(selecting, func(lane check.Lane) bool { return !lane.Guard && lane.Partial == nil }):
		case slices.ContainsFunc(selecting, func(lane check.Lane) bool { return lane.Partial != nil && lane.Partial(file) }):
			partial = append(partial, finding.DisplayPath(file))
		default:
			skipped = append(skipped, finding.DisplayPath(file))
		}
	}

	for _, note := range []struct {
		words string
		files []string
	}{
		{"no lane in this build analyses", skipped},
		{"only the shell in run: steps is checked in", partial},
	} {
		if len(note.files) == 0 {
			continue
		}
		if _, err := fmt.Fprintf(stderr, "actions-qa: %s %s\n", note.words, strings.Join(note.files, ", ")); err != nil {
			return err
		}
	}

	return nil
}

// noVerdict reports an analysis that could not cover what it should have.
func noVerdict(stderr io.Writer, cause error) int {
	if _, err := fmt.Fprintf(stderr, "actions-qa: no verdict: %s\n", finding.Escape(cause.Error())); err != nil {
		return ExitToolchainFault
	}

	return ExitNoVerdict
}
