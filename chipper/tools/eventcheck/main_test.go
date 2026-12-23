package main

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestDescribeUnknown(t *testing.T) {
	var b []byte
	b = protowire.AppendTag(b, 5, protowire.VarintType)
	b = protowire.AppendVarint(b, 73)
	b = protowire.AppendTag(b, 6, protowire.VarintType)
	b = protowire.AppendVarint(b, 1)
	b = protowire.AppendTag(b, 7, protowire.VarintType)
	b = protowire.AppendVarint(b, 2)
	b = protowire.AppendTag(b, 9, protowire.BytesType)
	b = protowire.AppendBytes(b, []byte{1, 2, 3})

	if got, want := describeUnknown(b), "5=73 6=1 7=2 9=bytes[3]"; got != want {
		t.Fatalf("describeUnknown = %q, want %q", got, want)
	}
	if got := describeUnknown(nil); got != "none" {
		t.Fatalf("describeUnknown(nil) = %q, want none", got)
	}
	if got := describeUnknown([]byte{0x28}); got != "(bad value for field 5)" {
		t.Fatalf("truncated varint: got %q", got)
	}
}

func TestRedact(t *testing.T) {
	if got := redact("AA:BB:CC:DD:EE:FF"); got != "…EE:FF" {
		t.Fatalf("redact = %q", got)
	}
}
