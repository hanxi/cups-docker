package legacyxls

import "testing"

func TestBIFF5PrintBandUsesWorkbookCodePage(t *testing.T) {
	s := sink{codePage: 1251}
	value, err := s.printBand([]byte{5, '&', 'L', 0xcc, 0xe8, 0xf0})
	if err != nil || value != "&LМир" {
		t.Fatalf("print band = %q, %v", value, err)
	}
}
