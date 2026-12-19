package biff

import "testing"

func TestSharedStringAcrossContinuedUTF16Records(t *testing.T) {
	chunks := [][]byte{
		{2, 0, 0, 0, 2, 0, 0, 0, 3, 0, 1, 'A', 0, 0x3d, 0xd8},
		{1, 0x00, 0xde, 1, 0, 0, 'B'},
	}
	values, err := parseSST(chunks)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0] != "A😀" || values[1] != "B" {
		t.Fatalf("decoded shared strings: %q", values)
	}
}
