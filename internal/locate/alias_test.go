package locate_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/locate"
)

// place is what a line must and must not be placed in: the job, and the step, by name.
type place struct {
	line      int
	job, step string
	want      bool
}

// pastTheAnchor is a column to the right of every anchor in these rows.
const pastTheAnchor = 80

func checkPlaces(t *testing.T, data string, places []place) {
	t.Helper()
	workflow := locate.Parse([]byte(data))
	for _, p := range places {
		if got := workflow.Within(p.line, pastTheAnchor, p.job, p.step); got != p.want {
			t.Errorf("Within(line %d, job %q, step %q) = %v, want %v", p.line, p.job, p.step, got, p.want)
		}
	}
}

// An alias repeats some lines; every other line is still where it is written.
func TestAnAliasLeavesOnlyTheLinesItRepeatsUnplaced(t *testing.T) {
	const scalar = `jobs:
  one:
    runs-on: &pool [self-hosted, linux]
    steps:
      - run: "true"
  two:
    runs-on: *pool
    steps:
      - run: "true"
`
	checkPlaces(t, scalar, []place{
		{2, "one", "", true},
		{6, "two", "", true},
		{5, "one", "", true},
		{7, "two", "", true},
		{3, "one", "", false}, // two runs on these labels as well
		{3, "two", "", false},
	})
}

func TestAnAnchoredStepBelongsToNoOneJobThatAnotherRepeatsItIn(t *testing.T) {
	const steps = `jobs:
  one:
    steps:
      - &shared
        name: build
        run: |
          make
          make check
      - name: own
        run: "true"
  two:
    steps:
      - *shared
      - name: other
        run: "true"
`
	checkPlaces(t, steps, []place{
		{2, "one", "", true},
		{11, "two", "", true},
		{10, "one", "own", true},
		{15, "two", "other", true},
		{5, "one", "", false},
		{8, "one", "", false},
		{8, "one", "build", false},
		{13, "two", "", true}, // the line that repeats it is two's alone
	})
}

// A step repeated inside its own job is that job's, and neither step's.
func TestAStepRepeatedInItsOwnJobIsInTheJobAndInNoStep(t *testing.T) {
	const repeated = `jobs:
  one:
    steps:
      - &again
        name: build
        run: make
      - *again
`
	checkPlaces(t, repeated, []place{
		{6, "one", "", true},
		{6, "one", "build", false},
	})
}

func TestAWholeJobRepeatedLeavesBothKeysPlacedAndItsBodyInNeither(t *testing.T) {
	const jobs = `jobs:
  one: &whole
    runs-on: linux
    steps:
      - run: make
  two: *whole
`
	// Line 2 holds the key of one and then the anchor: the key is one's alone.
	if w := locate.Parse([]byte(jobs)); !w.Within(2, 3, "one", "") || w.Within(2, 8, "one", "") || w.Within(2, 0, "one", "") {
		t.Error("before the anchor is one's; from the anchor on, or at no known column, is nobody's")
	}
	checkPlaces(t, jobs, []place{
		{6, "two", "", true},
		{3, "one", "", false},
		{5, "one", "", false},
		{5, "two", "", false},
	})
}

// A repeat of a repeat carries the inner lines as far as the outer one goes.
func TestAnAliasInsideARepeatedNodeCarriesItsLinesFurther(t *testing.T) {
	const nested = `jobs:
  one:
    env: &outer
      FIRST: &inner value
      SECOND: *inner
    steps:
      - run: "true"
  two:
    env: *outer
`
	checkPlaces(t, nested, []place{
		{4, "one", "", false},
		{7, "one", "", true},
		{9, "two", "", true},
	})
}

// A repeated node that the next key follows on its last line still holds that line.
func TestARepeatedFlowNodeHoldsItsLastLine(t *testing.T) {
	const flow = `jobs:
  one:
    env: {A: &both [first,
      second], B: c}
  two:
    env: {A: *both}
`
	checkPlaces(t, flow, []place{
		{3, "one", "", false},
		{4, "one", "", false},
		{6, "two", "", true},
	})
}

// Inside brackets a job, or a step, can end on the line where the next one's name stands: what is
// before that name is not the next one's.
func TestWhatEndsOnTheNextOnesLineIsNotTheNextOnes(t *testing.T) {
	const jobs = `jobs: {one: {runs-on: linux,
  steps: []}, two: {runs-on: linux,
  steps: []}}
`
	const steps = `jobs:
  one:
    steps: [{id: a, run: x,
      shell: bash}, {id: b,
      run: y}]
`
	const block = `jobs:
  one:
    steps:
      - id: a
        run: x
`
	cases := []struct {
		name, data   string
		line, column int
		job, step    string
		want         bool
	}{
		{"before the next job's name", jobs, 2, 3, "two", "", false},
		{"nor the one that ends there", jobs, 2, 3, "one", "", false},
		{"at no known column", jobs, 2, 0, "two", "", false},
		{"after the next job's name", jobs, 2, 20, "two", "", true},
		{"at the next job's name", jobs, 2, 15, "two", "", true},
		{"just before it", jobs, 2, 14, "two", "", false},
		{"the first job, whose line nothing else ends on", jobs, 1, 3, "one", "", true},
		{"at the next step's column", steps, 4, 21, "one", "b", true},
		{"just before that", steps, 4, 20, "one", "b", false},
		{"the first step", steps, 3, 5, "one", "a", true},
		{"before the next step", steps, 4, 7, "one", "b", false},
		{"still the job's", steps, 4, 7, "one", "", true},
		{"in the next step", steps, 4, 22, "one", "b", true},
		{"a block job's key line", block, 2, 3, "one", "", true},
		{"a block job's key line, column unknown", block, 2, 0, "one", "", true},
		{"a block step's first line", block, 4, 7, "one", "a", true},
	}
	for _, c := range cases {
		if got := locate.Parse([]byte(c.data)).Within(c.line, c.column, c.job, c.step); got != c.want {
			t.Errorf("%s: Within(%d, %d, %q, %q) = %v, want %v", c.name, c.line, c.column, c.job, c.step, got, c.want)
		}
	}
}

func TestAnAnchorOutsideTheJobsPlacesTheirOwnLinesAll(t *testing.T) {
	const outside = `env:
  WHERE: &pool linux
jobs:
  one:
    runs-on: *pool
`
	checkPlaces(t, outside, []place{
		{4, "one", "", true},
		{5, "one", "", true},
		{2, "one", "", false},
	})
}
