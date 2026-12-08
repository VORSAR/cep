package event_test

import (
	"strings"
)

// oracleRFC3339Ms is the oracle's timestamp step: a strict RFC 3339 reader,
// written here independently of package time and of the decoder. It returns the instant in ms since
// 1970-01-01T00:00:00Z, or false.
//
//	date-time   = full-date ("T" / "t") full-time
//	full-date   = 4DIGIT "-" 2DIGIT "-" 2DIGIT          ; month 01-12, day by month and leap year
//	full-time   = 2DIGIT ":" 2DIGIT ":" 2DIGIT ["." 1*DIGIT] time-offset   ; hour 00-23, minute 00-59, second 00-60
//	time-offset = "Z" / "z" / ("+" / "-") 2DIGIT ":" 2DIGIT                ; hour 00-23, minute 00-59
//
// Fraction digits past the third are dropped (rounding toward -inf, the fraction being added); a leap second
// :60 reads as that minute's :59.999, whatever its fraction.
func oracleRFC3339Ms(s string) (int64, bool) {
	num := func(i, n int) (int64, bool) {
		if i+n > len(s) {
			return 0, false
		}
		var v int64
		for _, c := range []byte(s[i : i+n]) {
			if c < '0' || c > '9' {
				return 0, false
			}
			v = v*10 + int64(c-'0')
		}
		return v, true
	}
	at := func(i int, c ...byte) bool { return i < len(s) && strings.IndexByte(string(c), s[i]) >= 0 }
	y, ok1 := num(0, 4)
	mo, ok2 := num(5, 2)
	d, ok3 := num(8, 2)
	h, ok4 := num(11, 2)
	mi, ok5 := num(14, 2)
	sec, ok6 := num(17, 2)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !at(4, '-') || !at(7, '-') || !at(10, 'T', 't') ||
		!at(13, ':') || !at(16, ':') {
		return 0, false
	}
	i := 19
	var frac int64 // ms
	if at(i, '.') {
		i++
		start := i
		for at(i, '0', '1', '2', '3', '4', '5', '6', '7', '8', '9') {
			if i-start < 3 {
				frac = frac*10 + int64(s[i]-'0')
			}
			i++
		}
		if i == start {
			return 0, false
		}
		for n := i - start; n < 3; n++ {
			frac *= 10
		}
	}
	var off int64 // seconds east of UTC
	switch rest := s[i:]; {
	case rest == "Z" || rest == "z":
	case len(rest) == 6 && (rest[0] == '+' || rest[0] == '-') && rest[3] == ':':
		oh, okh := num(i+1, 2)
		om, okm := num(i+4, 2)
		if !okh || !okm || oh > 23 || om > 59 {
			return 0, false
		}
		off = oh*3600 + om*60
		if rest[0] == '-' {
			off = -off
		}
	default:
		return 0, false
	}
	if mo < 1 || mo > 12 || d < 1 || d > oracleDaysIn(y, mo) || h > 23 || mi > 59 || sec > 60 {
		return 0, false
	}
	if sec == 60 {
		sec, frac = 59, 999
	}
	secs := oracleDaysFromCivil(y, mo, d)*86400 + h*3600 + mi*60 + sec - off
	return secs*1000 + frac, true
}

func oracleDaysIn(y, m int64) int64 {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// oracleDaysFromCivil is the proleptic Gregorian day number of y-m-d relative to 1970-01-01 (H. Hinnant's algorithm).
func oracleDaysFromCivil(y, m, d int64) int64 {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	doy := (153*((m+9)%12)+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}
