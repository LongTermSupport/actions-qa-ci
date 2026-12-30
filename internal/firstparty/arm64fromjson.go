package firstparty

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// fromJSONReference matches a value that is one fromJSON call and nothing else.
var fromJSONReference = regexp.MustCompile(`(?is)^\$\{\{\s*fromJSON\s*\((.*)\)\s*\}\}$`)

// expressionToken is one token of the argument of fromJSON, as far as this check follows one: an
// input, a string, true or false, !, && or ||.
var expressionToken = regexp.MustCompile(`^\s*(inputs\.[A-Za-z_][A-Za-z0-9_-]*|'(?:[^']|'')*'|true\b|false\b|&&|\|\||!)`)

// expressionValue is the value of an operand: its text, and whether GitHub takes it as true.
type expressionValue struct {
	text   string
	truthy bool
}

// fromJSONOfInputs is what a fromJSON call over the inputs stands for: its argument worked out
// with the known values, then read as JSON. The second result is false when the argument uses
// anything else, needs an input that is not known, or does not give JSON.
func fromJSONOfInputs(text string, values map[string]*yaml.Node) (*yaml.Node, bool) {
	call := fromJSONReference.FindStringSubmatch(strings.TrimSpace(text))
	if call == nil {
		return nil, false
	}
	var tokens []string
	for rest := call[1]; strings.TrimSpace(rest) != ""; {
		match := expressionToken.FindStringSubmatch(rest)
		if match == nil {
			return nil, false
		}
		tokens = append(tokens, match[1])
		rest = rest[len(match[0]):]
	}
	result, known := anyOf(tokens, values)
	if !known || !json.Valid([]byte(result.text)) {
		return nil, false
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(result.text), &document); err != nil || len(document.Content) != 1 {
		return nil, false
	}

	return document.Content[0], true
}

// anyOf is an || of && chains, which bind tighter: the first chain that is true, or else the
// last one. A chain after a true one is not looked at, as GitHub does not.
func anyOf(tokens []string, values map[string]*yaml.Node) (expressionValue, bool) {
	start := 0
	for i := 0; i <= len(tokens); i++ {
		if i < len(tokens) && tokens[i] != "||" {
			continue
		}
		result, known := allOf(tokens[start:i], values)
		if !known || result.truthy || i == len(tokens) {
			return result, known
		}
		start = i + 1
	}

	return expressionValue{}, false
}

// allOf is an && chain: the first operand that is not true, or else the last one.
func allOf(tokens []string, values map[string]*yaml.Node) (expressionValue, bool) {
	var result expressionValue
	for {
		negations := 0
		for len(tokens) > 0 && tokens[0] == "!" {
			negations++
			tokens = tokens[1:]
		}
		if len(tokens) == 0 {
			return expressionValue{}, false
		}
		value, known := operand(tokens[0], values)
		if !known {
			return expressionValue{}, false
		}
		for range negations {
			value = boolean(!value.truthy)
		}
		result, tokens = value, tokens[1:]
		switch {
		case len(tokens) == 0, !result.truthy:
			return result, true
		case tokens[0] != "&&":
			return expressionValue{}, false
		}
		tokens = tokens[1:]
	}
}

func boolean(value bool) expressionValue {
	if value {
		return expressionValue{text: "true", truthy: true}
	}

	return expressionValue{text: "false"}
}

// isZero says whether a YAML number is zero, in any of the ways one is written. The second result
// is false for a number this check cannot read.
func isZero(text string) (bool, bool) {
	if whole, err := strconv.ParseInt(text, 0, 64); err == nil {
		return whole == 0, true
	}
	decimal, err := strconv.ParseFloat(text, 64)

	return err == nil && decimal == 0, err == nil
}

// operand is the value of one input, string or boolean.
func operand(token string, values map[string]*yaml.Node) (expressionValue, bool) {
	switch {
	case token == "true", token == "false":
		return boolean(token == "true"), true
	case strings.HasPrefix(token, "'"):
		text := strings.ReplaceAll(token[1:len(token)-1], "''", "'")

		return expressionValue{text: text, truthy: text != ""}, true
	case strings.HasPrefix(token, "inputs."):
		value := values[strings.ToLower(strings.TrimPrefix(token, "inputs."))]
		if value == nil || value.Kind != yaml.ScalarNode {
			return expressionValue{}, false
		}
		switch value.ShortTag() {
		case "!!bool":
			return boolean(strings.EqualFold(value.Value, "true")), true
		case "!!null":
			return expressionValue{}, true
		case "!!int", "!!float":
			zero, known := isZero(value.Value)

			return expressionValue{text: value.Value, truthy: !zero}, known
		}

		return expressionValue{text: value.Value, truthy: value.Value != ""}, true
	}

	return expressionValue{}, false
}
