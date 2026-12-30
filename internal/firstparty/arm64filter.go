package firstparty

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// GitHub turns each exclude or include entry into one comparison for each of its leaves,
// matrix.<path> == <literal>, all of which must hold (actions/runner, MatrixBuilder.cs). So an
// entry names part of a value, in any order, and compares as the == operator does.

// verdict is whether a filter matches a value. The order matters: of the verdicts on the leaves of
// a filter, the lowest stands.
type verdict int

const (
	differs  verdict = iota // a leaf is certainly unequal
	doubtful                // no leaf is, but one is compared with an unread expression
	matches                 // every leaf is certainly equal
)

// filterMatch says whether a filter matches a value, which is nil where the matrix has none.
func filterMatch(value, filter *yaml.Node) verdict {
	value, filter = resolve(value), resolve(filter)
	if value != nil && value.Kind == yaml.ScalarNode && unread(value) {
		return doubtful
	}
	result := matches
	switch filter.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(filter.Content); i += 2 {
			result = min(result, filterMatch(field(value, filter.Content[i].Value), filter.Content[i+1]))
		}
	case yaml.SequenceNode:
		for i, item := range filter.Content {
			var at *yaml.Node
			if value != nil && value.Kind == yaml.SequenceNode && i < len(value.Content) {
				at = value.Content[i]
			}
			result = min(result, filterMatch(at, item))
		}
	default:
		switch {
		case unread(filter):
			return doubtful
		case !looselyEqual(value, filter):
			return differs
		}
	}

	return result
}

// field is the value a mapping holds under a name, compared without regard to case, as GitHub
// reads a context; nil when there is none.
func field(node *yaml.Node, name string) *yaml.Node {
	node = resolve(node)
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if strings.EqualFold(node.Content[i].Value, name) {
			return resolve(node.Content[i+1])
		}
	}

	return nil
}

// looselyEqual is the == of a GitHub expression between a value, nil for null, and a literal: two
// strings without regard to case, anything else as numbers. A mapping or a list equals no literal.
func looselyEqual(value, literal *yaml.Node) bool {
	if value != nil && value.Kind != yaml.ScalarNode {
		return false
	}
	if value != nil && isText(value) && isText(literal) {
		return strings.EqualFold(value.Value, literal.Value)
	}

	return asNumber(value) == asNumber(literal)
}

// quotedStyles are the ways of writing a scalar that make it a string whatever it says.
const quotedStyles = yaml.DoubleQuotedStyle | yaml.SingleQuotedStyle | yaml.LiteralStyle | yaml.FoldedStyle

// plainWords are the unquoted scalars GitHub reads as a boolean or a null, with the number each
// converts to.
var plainWords = map[string]float64{
	"true": 1, "True": 1, "TRUE": 1, "false": 0, "False": 0, "FALSE": 0,
	"": 0, "~": 0, "null": 0, "Null": 0, "NULL": 0,
}

// isText says whether GitHub reads a scalar as a string: one that is quoted or tagged so, or an
// unquoted one that is no boolean, null or number as its own reader has them (actions/runner,
// YamlObjectReader.cs), which the YAML library's tags do not follow.
func isText(node *yaml.Node) bool {
	if node.Style&quotedStyles != 0 || (node.Style&yaml.TaggedStyle != 0 && node.ShortTag() == "!!str") {
		return true
	}
	if _, word := plainWords[node.Value]; word {
		return false
	}
	_, number := githubNumber(node.Value)

	return !number
}

// asNumber is a scalar as GitHub converts it to compare it with another type. NaN equals nothing.
func asNumber(node *yaml.Node) float64 {
	if node == nil {
		return 0
	}
	text := node.Value
	if isText(node) {
		if text = strings.TrimSpace(text); text == "" {
			return 0
		}
	} else if number, word := plainWords[text]; word {
		return number
	}
	if number, ok := githubNumber(text); ok {
		return number
	}

	return math.NaN()
}

// decimalNumber is a number in decimal: a leading zero does not make it octal, and it takes no
// underscore.
var decimalNumber = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)

// githubNumber is the number a text is to GitHub. The second result is false when it is none.
func githubNumber(text string) (float64, bool) {
	for prefix, base := range map[string]int{"0x": 16, "0o": 8} {
		if digits, ok := strings.CutPrefix(text, prefix); ok {
			whole, err := strconv.ParseUint(digits, base, 64)

			return float64(whole), err == nil
		}
	}
	switch strings.ToLower(text) {
	case ".inf", "+.inf":
		return math.Inf(1), true
	case "-.inf":
		return math.Inf(-1), true
	case ".nan":
		return math.NaN(), true
	}
	if !decimalNumber.MatchString(text) {
		return 0, false
	}
	decimal, err := strconv.ParseFloat(text, 64)

	return decimal, err == nil
}
