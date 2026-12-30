package firstparty

import (
	"math"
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

// isText says whether GitHub reads a scalar as a string: anything but a boolean, a number or a
// null, a date among them, which the YAML library tags apart.
func isText(node *yaml.Node) bool {
	switch node.ShortTag() {
	case "!!bool", "!!int", "!!float", "!!null":
		return false
	}

	return true
}

// asNumber is a scalar as GitHub converts it to compare it with another type. NaN equals nothing.
func asNumber(node *yaml.Node) float64 {
	if node == nil || node.ShortTag() == "!!null" {
		return 0
	}
	text := strings.TrimSpace(node.Value)
	switch {
	case node.ShortTag() == "!!bool":
		if strings.EqualFold(text, "true") {
			return 1
		}

		return 0
	case text == "":
		return 0
	}
	if whole, err := strconv.ParseInt(text, 0, 64); err == nil {
		return float64(whole)
	}
	decimal, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return math.NaN()
	}

	return decimal
}
