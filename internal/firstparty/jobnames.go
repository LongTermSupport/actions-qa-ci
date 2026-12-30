package firstparty

import (
	"math"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// GitHub names a leg of a matrix job whose name holds no expression by appending the leg's values
// to it (actions/runner, MatrixBuilder.cs and JobNameBuilder.cs).

// maxJobName is the length GitHub cuts a job's name to, its last three characters becoming dots.
const maxJobName = 100

// legName is the name GitHub gives the i-th combination of a matrix job called name: the values of
// the matrix's own keys in their order, a mapping's or a list's leaf by leaf, and not those an
// include added; a combination an include entry made by itself is named from all of the entry. The
// second result is false when a value is not known.
func legName(name string, matrix *yaml.Node, expanded legs, i int) (string, bool) {
	var keys []*yaml.Node
	if own := i - (len(expanded.combinations) - len(expanded.entries)); own >= 0 {
		keys = expanded.entries[own].Content
	} else if matrix = resolve(matrix); matrix.Kind == yaml.MappingNode {
		keys = matrix.Content
	}

	var values []string
	for k := 0; k+1 < len(keys); k += 2 {
		key := keys[k].Value
		if key == "include" || key == "exclude" {
			continue
		}
		if !appendValues(&values, expanded.combinations[i].lookup([]string{key})) {
			return "", false
		}
	}
	if len(values) > 0 {
		name += " (" + strings.Join(values, ", ") + ")"
	}
	if runes := []rune(name); len(runes) > maxJobName {
		name = string(runes[:maxJobName-3]) + "..."
	}

	return name, true
}

// appendValues adds what a matrix value contributes to a job's name.
func appendValues(into *[]string, value *yaml.Node) bool {
	value = resolve(value)
	if value == nil {
		return false
	}
	switch value.Kind {
	case yaml.MappingNode:
		for i := 1; i < len(value.Content); i += 2 {
			if !appendValues(into, value.Content[i]) {
				return false
			}
		}
	case yaml.SequenceNode:
		for _, item := range value.Content {
			if !appendValues(into, item) {
				return false
			}
		}
	default:
		text, known := printed(value)
		if !known {
			return false
		}
		if text != "" {
			*into = append(*into, text)
		}
	}

	return true
}

// printed is a scalar as GitHub writes it into a name; a null is written as nothing. The second
// result is false for an expression, and for a number too large to be sure of its form.
func printed(value *yaml.Node) (string, bool) {
	if unread(value) {
		return "", false
	}
	if isText(value) {
		return value.Value, true
	}
	if _, word := plainWords[value.Value]; word {
		lower := strings.ToLower(value.Value)
		if lower == "true" || lower == "false" {
			return lower, true
		}

		return "", true
	}
	number, ok := githubNumber(value.Value)
	if !ok || math.IsNaN(number) || math.Abs(number) >= 1e15 {
		return "", false
	}

	return strconv.FormatFloat(number, 'f', -1, 64), true
}
