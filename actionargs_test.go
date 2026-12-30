package actionsqaci_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The composite action's last step must pass every word of the args input to actions-qa, however
// the calling workflow lays the value out. A word on a later line that is dropped is a flag, a
// lane or a file that is silently not checked. The step's own script is run here, with a stand-in
// for the program that records what it is given.
func TestTheActionPassesEveryLineOfArgs(t *testing.T) {
	data, err := os.ReadFile("action.yml")
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}
	script := ""
	for _, step := range action.Runs.Steps {
		if step.Name == "Run actions-qa" {
			script = step.Run
		}
	}
	if script == "" {
		t.Fatal("action.yml has no step named Run actions-qa with a script")
	}

	bin := t.TempDir()
	stand := "#!/bin/sh\nfor word in \"$@\"; do printf '[%s]' \"$word\"; done\n"
	if err := os.WriteFile(filepath.Join(bin, "actions-qa"), []byte(stand), 0o700); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct{ args, want string }{
		"one line":                   {"check --format github", "[check][--format][github]"},
		"a block of lines":           {"check\n  --online\n--format github\n", "[check][--online][--format][github]"},
		"lines ending in CR and LF":  {"check\r\n--online\r\n", "[check][--online]"},
		"a pattern is not expanded":  {"check *", "[check][*]"},
		"a blank line between words": {"check\n\n--online", "[check][--online]"},
	}
	for name, c := range cases {
		command := exec.Command("bash", "-c", script)
		command.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "INPUT_ARGS="+c.args)
		out, err := command.CombinedOutput()
		if err != nil || string(out) != c.want {
			t.Errorf("%s: actions-qa was given %s (error %v), want %s", name, out, err, c.want)
		}
	}
}
