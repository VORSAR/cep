package main

import "io"

// runCovered is K2-del's covered-statement form, astequal -covered <map.json> <before-rev> [<after-rev>]: each Go
// removal with a covered proof, its package's covered blocks compared at both sides.
func runCovered(_ string, _ []string, stdout, _ io.Writer) int {
	return printRenameVerdict(verdict{refused: []string{"covered is not built"}}, stdout)
}
