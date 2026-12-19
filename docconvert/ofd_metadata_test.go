package docconvert

import (
	"strings"
	"testing"
)

func TestOFDManifestDateRepairOnlyChangesPrintMetadata(t *testing.T) {
	const input = `<o:OFD xmlns:o="http://www.ofdspec.org" xmlns:ext="custom">
<o:DocBody><o:DocInfo>
  <o:CreationDate>D:20220708103442+02&apos;34&apos;</o:CreationDate>
  <o:ModDate>2014-8-24T12:4:44</o:ModDate>
  <ext:ModDate>2014-8-24T12:4:44</ext:ModDate>
  <o:Creator>Producer &amp; friends</o:Creator>
</o:DocInfo><o:DocRoot>Doc/Document.xml</o:DocRoot></o:DocBody></o:OFD>`
	want := strings.Replace(input, "D:20220708103442+02&apos;34&apos;", "2022-07-08T10:34:42+02:34", 1)
	want = strings.Replace(want, "2014-8-24T12:4:44", "2014-08-24T12:04:44", 1)
	if got := string(normalizeOFDManifestDates([]byte(input))); got != want {
		t.Fatalf("unexpected metadata rewrite:\n%s\nwant:\n%s", got, want)
	}
	signed := strings.Replace(input, "</o:DocBody>", "<o:Signatures>sign.xml</o:Signatures></o:DocBody>", 1)
	if got := normalizeOFDManifestDates([]byte(signed)); got != nil {
		t.Fatal("signed manifest was rewritten")
	}
}
