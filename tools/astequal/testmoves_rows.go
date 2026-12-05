package main

import "fmt"

// repeatItem is a moved test's race-repeat row item as K5 prints it: the largest --repeat count of the race rows
// holding the test's directory, and those rows' tiers.
func repeatItem(count int, tiers []string) string {
	return fmt.Sprintf("race-repeat count=%d tiers=%v", count, tiers)
}

// deferredRepeatLine is the line K5 prints with exit 0 when a test's first move into a test package that has no
// --repeat row yet leaves its race-repeat item (item) unmet at toDir; the ledger holds the deferral, and the next
// commit must register the row.
func deferredRepeatLine(fromID, toID, item, toDir string) string {
	return fmt.Sprintf("rows %s -> %s: %s deferred: %s has no --repeat row yet; the next commit registers one",
		fromID, toID, item, toDir)
}
