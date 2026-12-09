package validate

// The program pieces the package's tests share.

// Pieces of the test programs: a pattern tail, a timed stream's time clause with idleness, and a given timestamp.
const (
	patternTail    = " within 5 min after match skip past last late events drop select "
	idleTimeClause = " time ts watermark bounded 1 min idle after 1 min;\n"
	givenTs        = "timestamp '2026-01-01T10:00:00Z'"
)
