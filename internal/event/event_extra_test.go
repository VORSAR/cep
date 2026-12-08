package event

import (
	"errors"
)

// Sources cited below:
//   r<n>           - NewSchema's rule n, numbered as in schema_test.go
//   NewSchema doc  - event.go's NewSchema comment: on error the zero Schema; each rule's message is distinct
//                    and names the offending attribute where there is one; when several rules are broken, the
//                    one reported is the first in this order: r1, r2, then each attribute in declaration order
//                    (its name, r3 and r4, then its type, r5), then r6, r7
//   ADR-0010 §1    - the steady-state hot path allocates nothing per event; every buffer that releases
//                    events sorts them with Compare (ARCHITECTURE §4)

// ruleSentinels holds each rule's sentinel, r1 at index 0 through r7 at index 6.
func ruleSentinels() []error {
	return []error{
		errEmptyStream, errNoAttrs, errEmptyAttrName, errDuplicateAttrName,
		errInvalidAttrType, errTimeAttrRange, errTimeAttrType,
	}
}

// rulesReported lists the rule numbers (1 to 7) whose sentinel err wraps, in rule order.
func rulesReported(err error) []int {
	var rules []int
	for i, s := range ruleSentinels() {
		if errors.Is(err, s) {
			rules = append(rules, i+1)
		}
	}
	return rules
}
