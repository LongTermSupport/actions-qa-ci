package listing_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/listing"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestNarrowListsWhatTheRecordKeepsLonger(t *testing.T) {
	reg := narrowingRegistry(t)
	rec := &record.Record{ArtefactRetention: []record.RetentionEntry{
		{Path: ".github/workflows/release.yml", Job: "build", Days: 14, Line: 3},
		{Path: ".github/actions/pack/action.yml", Days: 7, Line: 7},
	}}
	entries := []listing.Entry{{ID: "actionsqaci.artefactRetention"}}

	listing.Narrow(reg, entries, rec)

	want := []string{
		"job build of .github/workflows/release.yml may keep an artefact 14 days, by .github/actions-qa-ci.yml:3",
		".github/actions/pack/action.yml may keep an artefact 7 days, by .github/actions-qa-ci.yml:7",
	}
	if !slices.Equal(entries[0].NarrowedBy, want) {
		t.Errorf("narrowed by %q, want %q", entries[0].NarrowedBy, want)
	}
}
