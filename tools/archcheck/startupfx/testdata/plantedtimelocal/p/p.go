package p

import "time"

var a = time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)

var b = time.UnixMilli(0).Format("15")

var c = time.UnixMilli(0).UTC().Format("15")

var d = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
