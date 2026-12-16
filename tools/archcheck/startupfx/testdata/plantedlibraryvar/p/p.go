package p

import (
	"crypto"
	"encoding/base64"
	"encoding/binary"
	"image"
	"io"
	"math/bits"
	"net/http"
	"unicode/utf8"
)

var registered = crypto.SHA1.Available()

var client = http.DefaultClient

var encoding = base64.StdEncoding

var formats = image.RegisterFormat != nil

// None of these reads a variable a library changes.

var ends = []error{io.EOF, io.ErrUnexpectedEOF}

var width = bits.Len(7)

var valid = utf8.FullRuneInString("a")

var order = binary.LittleEndian
