package p

import (
	"flag"
	"os"
)

var n = flag.Bool("cepz", os.Setenv("CEP_Z", "1") == nil, "usage")
