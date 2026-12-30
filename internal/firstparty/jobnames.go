package firstparty

import (
	"math"
	"slices"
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
// include added; a combination an include entry made by itself is named from all of the entry, the
// values of the matrix's keys first and then the rest, each in the entry's order
// (MatrixInclude.GetUnmatchedVectors). The second result is false when a value is not known.
func legName(name string, matrix *yaml.Node, expanded legs, i int) (string, bool) {
	keys := matrixKeys(matrix)
	if own := i - (len(expanded.combinations) - len(expanded.entries)); own >= 0 {
		keys = entryKeys(expanded.entries[own], keys)
	}

	var values []string
	for _, key := range keys {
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

// matrixKeys are the keys of a matrix that have values of their own, in their order.
func matrixKeys(matrix *yaml.Node) []string {
	var keys []string
	if matrix = resolve(matrix); matrix.Kind != yaml.MappingNode {
		return keys
	}
	for i := 0; i+1 < len(matrix.Content); i += 2 {
		if key := matrix.Content[i].Value; key != "include" && key != "exclude" {
			keys = append(keys, key)
		}
	}

	return keys
}

// entryKeys are the keys of an include entry, those the matrix has first. GitHub compares the
// names without regard to case.
func entryKeys(include *yaml.Node, matrix []string) []string {
	var own, extra []string
	for i := 0; i+1 < len(include.Content); i += 2 {
		key := include.Content[i].Value
		if slices.ContainsFunc(matrix, func(name string) bool { return strings.EqualFold(name, key) }) {
			own = append(own, key)
		} else {
			extra = append(extra, key)
		}
	}

	return append(own, extra...)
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
