package link

import (
	"strings"
	"testing"
)

func TestParseMarkdownSourceOffsets(t *testing.T) {
	line := "本文 [α](<../record/%31.md?x#章> \"quoted\") and [**β**](2.md)"
	body := "~~~\n[no](1.md)\n~~~\n" + line + "\n`[skip](2.md)` ![figure](1.md) [outside](https://host/2.md) [remote](//host/2.md) [file](/1.md) \\[skip](4.md) [fragment](#hello)\n"
	got := ParseMarkdown(body)
	if len(got) != 2 {
		t.Fatalf("links %+v", got)
	}
	for i, raw := range []string{"../record/%31.md", "2.md"} {
		d := got[i]
		if d.Line != 3 || line[d.Start:d.End] != raw || line[d.Open] != '[' || line[d.Close-1] != ')' || !strings.Contains(line[d.Open:d.Close], raw) {
			t.Errorf("offsets %+v", d)
		}
	}
	if got[0].Target != "../record/1.md" || got[0].Fragment != "章" {
		t.Fatal(got)
	}
}
