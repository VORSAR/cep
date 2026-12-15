package p

import "flag"

var name = flag.String("name", "x", "the name")

var verbose = flag.CommandLine.Bool("v2", false, "verbose")
