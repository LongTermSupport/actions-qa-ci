package agentsummary_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/agentsummary"
)

// A marker on a line of its own that is not exactly the marker is a region somebody meant, and
// taking it for none would pass a stale summary, or write a second one beside it.
func TestAMarkerOnItsOwnLineThatIsNotExactIsRefused(t *testing.T) {
	for name, file := range map[string]string{
		"indented":         "  " + agentsummary.Begin + "\n  old\n  " + agentsummary.End + "\n",
		"indented by tab":  "\t" + agentsummary.Begin + "\n",
		"trailing space":   agentsummary.Begin + " \nold\n" + agentsummary.End + " \n",
		"byte order mark":  "\ufeff" + agentsummary.Begin + "\n",
		"only the end one": "text\n  " + agentsummary.End + "\n",
	} {
		if line, found, err := agentsummary.BeginLine([]byte(file)); err == nil {
			t.Errorf("%s: line %d, found %v, no error; want an error", name, line, found)
		}
		if got, err := agentsummary.Splice([]byte(file), agentsummary.Begin+"\n"+agentsummary.End); err == nil {
			t.Errorf("%s: written as %q; want it refused", name, got)
		}
	}
}

// A marker named within a line of prose is not a marker.
func TestAMarkerNamedInASentenceIsNoRegion(t *testing.T) {
	line, found, err := agentsummary.BeginLine([]byte("The region starts at `" + agentsummary.Begin + "`.\n"))
	if err != nil || found {
		t.Errorf("line %d, found %v, error %v; want no region", line, found, err)
	}
}
