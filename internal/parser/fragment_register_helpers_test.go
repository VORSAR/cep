package parser

// The rule-fragment check's register: tools/allowlists/fragments.json as the check reads it, and
// FragmentValidatorCases, the register's validator entries for the external test package.

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
)

// registerPath is the register, from this package's directory.
const registerPath = "../../tools/allowlists/fragments.json"

// fragmentRegister is tools/allowlists/fragments.json as the fragment test reads it: its rule, and each entry's
// target and reason.
type fragmentRegister struct {
	Rule    string `json:"rule"`
	Entries []struct {
		Target string `json:"target"`
		Reason string `json:"reason"`
	} `json:"entries"`
}

// registerEntry is one register entry read: the example, and its reason as written.
type registerEntry struct {
	invalidExample
	Reason string
}

// readRegister reads the register at path: each entry's target is `<file>: <span>`; its reason begins with the
// stage token (grammar:, lowering:, validator: <code> <pkg>.<Test>/<case>).
func readRegister(path string) ([]registerEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var reg fragmentRegister
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if reg.Rule != "fragments" {
		return nil, fmt.Errorf("%s: rule is %q, not fragments", path, reg.Rule)
	}
	out := make([]registerEntry, 0, len(reg.Entries))
	for _, e := range reg.Entries {
		file, span, ok := strings.Cut(e.Target, ": ")
		if !ok {
			return nil, fmt.Errorf("%s: target %q is not <file>: <span>", path, e.Target)
		}
		stage, _, _ := strings.Cut(strings.TrimSpace(e.Reason), ":")
		if f := strings.Fields(stage); len(f) > 0 {
			stage = f[0]
		}
		out = append(out, registerEntry{invalidExample{File: file, Span: span, Stage: stage}, e.Reason})
	}
	return out, nil
}

// FragmentValidatorCase is one validator-stage register entry as fragment_validator_test.go (package parser_test,
// which may import the validator) re-runs it: the span, its kind from its marker in its document, the span bound,
// and the code its reason lists (`validator: <code> <pkg>.<Test>/<case>`).
type FragmentValidatorCase struct {
	File, Span, Kind, Bound, Code string
}

// FragmentValidatorCases reads the register at registerFile and gives its validator entries; root is the
// repository root the entries' files are read from. A missing register is an error naming it.
func FragmentValidatorCases(root, registerFile string) ([]FragmentValidatorCase, error) {
	entries, err := readRegister(registerFile)
	if err != nil {
		return nil, err
	}
	var out []FragmentValidatorCase
	taken := map[invalidExample]int{} // the occurrences earlier entries for the same span took
	for _, e := range entries {
		if e.Stage != stageValidator {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(e.Reason), stageValidator+":"))
		if len(fields) < 2 {
			return nil, fmt.Errorf("%s: %s: reason %q is not validator: <code> <pkg>.<Test>/<case>", registerFile, e.Span, e.Reason)
		}
		doc, err := os.ReadFile(root + "/" + e.File)
		if err != nil {
			return nil, err
		}
		after, ok := string(doc), true
		for range taken[e.invalidExample] + 1 { // this entry's occurrence: its kind is read there
			if _, after, ok = strings.Cut(after, "`"+e.Span+"`<!--cep-invalid:"); !ok {
				break
			}
		}
		taken[e.invalidExample]++
		kind, _, closed := strings.Cut(after, "-->")
		if !ok || !closed {
			return nil, fmt.Errorf("%s: %s: no <!--cep-invalid:<kind>--> marker after the span", e.File, e.Span)
		}
		bound, err := bindPlaceholders(e.Span)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", e.File, e.Span, err)
		}
		out = append(out, FragmentValidatorCase{File: e.File, Span: e.Span, Kind: kind, Bound: bound, Code: fields[0]})
	}
	return out, nil
}
