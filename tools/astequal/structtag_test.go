package main

import (
	"reflect"
	"testing"
)

// TestLookupStructTagMatchesReflect requires lookupStructTag to answer every tag and key exactly as the standard
// library's reflect.StructTag.Lookup does, malformed tags included.
func TestLookupStructTagMatchesReflect(t *testing.T) {
	t.Parallel()
	tags := []string{
		``,
		`json:"name"`,
		`json:"name,omitempty" xml:"other"`,
		`  json:"lead"   xml:"spaces"  `,
		`json:"first" json:"second"`,
		`json:"a\"b" xml:"c"`,
		`json:"tab\tnew\nline"`,
		`json:"bad\q" xml:"after"`,
		`json:"é\x41"`,
		`json:"unterminated`,
		`json:name`,
		`json: "space"`,
		`json :"space"`,
		`:"noname"`,
		`json`,
		`json:`,
		`"json":"quoted"`,
		"js\x7fon:\"del\"",
		"js\x01on:\"ctl\"",
		`json:"" xml:"empty json"`,
		`xml:"x",json:"comma"`,
		`a:"1" b:"2" c:"3"`,
		`json:"trailing\"`,
		`json:"end\\" xml:"next"`,
	}
	keys := []string{"json", "xml", "a", "b", "c", "", "missing", "js\x7fon", "parser"}
	for _, tag := range tags {
		for _, key := range keys {
			wantValue, wantOK := reflect.StructTag(tag).Lookup(key)
			gotValue, gotOK := lookupStructTag(tag, key)
			if gotValue != wantValue || gotOK != wantOK {
				t.Errorf("lookupStructTag(%q, %q) = %q, %v; reflect says %q, %v", tag, key, gotValue, gotOK,
					wantValue, wantOK)
			}
		}
	}
}
