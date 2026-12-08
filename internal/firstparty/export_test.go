package firstparty

import (
	"fmt"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// MatrixCombinations expands the matrix of a job written as YAML, for the tests: each combination
// as its keys and values, sorted and joined (a value not known is ?), the combinations sorted, and
// whether the expansion is complete.
func MatrixCombinations(job string) ([]string, bool, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(job), &document); err != nil {
		return nil, false, err
	}
	if len(document.Content) == 0 {
		return nil, false, fmt.Errorf("the job is empty")
	}
	expanded := matrixLegs(document.Content[0])
	var combinations []string
	for _, l := range expanded.combinations {
		var pairs []string
		for key, value := range l {
			text := "?"
			if value != nil {
				text = value.Value
			}
			pairs = append(pairs, key+"="+text)
		}
		sort.Strings(pairs)
		combinations = append(combinations, strings.Join(pairs, ","))
	}
	sort.Strings(combinations)

	return combinations, expanded.complete, nil
}
