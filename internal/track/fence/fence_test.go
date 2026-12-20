package fence

import (
	"strings"
	"testing"
)

func TestReplaceOnlyTopLevelClosedBlocks(t *testing.T) {
	const examples = "````markdown\n```dashboard\ninner\n```\n````\n~~~\n```dashboard\nnested\n```\n~~~\n"
	const open = "```dashboard\nunclosed\n"
	body := examples + "```Dashboard title\na\n````\n~~~dashboard\nb\n~~~\n" + open
	want := examples + "A\nB\n" + open
	if got := Replace(body, "dashboard", strings.ToUpper); got != want {
		t.Fatalf("replacement changed a literal fence: got %q want %q", got, want)
	}
}
