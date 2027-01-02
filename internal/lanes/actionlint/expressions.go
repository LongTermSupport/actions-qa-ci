package actionlint

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	upstream "github.com/rhysd/actionlint"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// expressionKind is actionlint's kind for a ${{ }} expression, and untrusted is how its message
// says that the expression writes input anyone can choose into a script.
const (
	expressionKind = "expression"
	untrusted      = "potentially untrusted"
)

// untrustedInScript are the findings for the input anyone can choose that a composite action's
// script writes into itself, each at the script's key and naming its place in the script.
//
// Each ${{ }} is read by itself. actionlint gives up on a string at its first faulty expression,
// and outside its workflow every use of inputs or of another step's output is one, so a script
// handed to it whole would hide what follows. Only untrusted input is kept: whatever else is
// said of an expression here is about a workflow the action is not in. An expression that does
// not parse writes nothing and is passed over.
func untrustedInScript(path string, step scriptStep) ([]finding.Finding, error) {
	const opening = "${{"
	var found []finding.Finding
	script := step.written()
	for from := 0; ; {
		at := strings.Index(script[from:], opening)
		if at < 0 {
			return found, nil
		}
		at += from
		from = at + len(opening)

		lexer := upstream.NewExprLexer(script[from:])
		node, parseErr := upstream.NewExprParser().Parse(lexer)
		if parseErr != nil {
			continue
		}
		// What the expression holds is its own: an opening in a string literal begins nothing.
		from += lexer.Offset()
		_, errs := upstream.NewExprSemanticsChecker(true, nil).Check(node)
		var said []string
		for _, e := range errs {
			if strings.Contains(e.Message, untrusted) {
				said = append(said, e.Message)
			}
		}
		slices.Sort(said)
		before := script[:at]
		line, column := strings.Count(before, "\n")+1, utf8.RuneCountInString(before[strings.LastIndex(before, "\n")+1:])+1
		for _, text := range slices.Compact(said) {
			message := fmt.Sprintf("%s (script line %d, column %d)", text, line, column)
			converted, err := Convert(path, []*upstream.Error{{Message: message, Line: step.line, Column: step.column, Kind: expressionKind}})
			if err != nil {
				return nil, err
			}
			found = append(found, converted...)
		}
	}
}
