package actionlint

import "testing"

// A release of actionlint that declares one of these itself makes the declaration here redundant:
// this fails on that bump, so that jobcontext.go is removed rather than left overriding upstream.
func TestTheCompiledInActionlintStillLacksTheWorkflowPropertiesOfTheJobContext(t *testing.T) {
	if len(declaredByUpstream) != 0 {
		t.Errorf("actionlint %s declares job.%v itself: remove the declaration in jobcontext.go", Version, declaredByUpstream)
	}
}
