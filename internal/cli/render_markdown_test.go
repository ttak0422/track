package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderMarkdownNote(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "article.MARKDOWN")
	output := filepath.Join(dir, "report.html")
	input := "# Findings\n\nNotes written.\n\n~~~viewspec\n" + `{"version":2,"mark":"line","data":{"kind":"metric","source":"counts.jsonl"},"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]}}` + "\n~~~\n"
	for path, data := range map[string]string{spec: input, output: "preserved", filepath.Join(dir, "counts.jsonl"): `{"time":"today","name":"notes","value":9}`} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, opts := range [][]string{nil, {"--layout", "typo"}, {"--renderer", "svg", "--data-dir", dir}, {"--out", spec, "--data-dir", dir}} {
		message, code := capture(t, func() int { return Run(append([]string{"render", "--spec", spec, "--out", output}, opts...)) })
		if code == 0 {
			t.Errorf("accepted %v: %s", opts, message)
		}
	}
	for path, want := range map[string]string{spec: input, output: "preserved"} {
		if v, err := os.ReadFile(path); err != nil || string(v) != want {
			t.Errorf("overwrote %s on error", path)
		}
	}
	message, code := capture(t, func() int {
		return Run([]string{"render", "--spec", spec, "--out", output, "--data-dir", dir, "--layout", "beside"})
	})
	if code != 0 || !strings.Contains(message, `"blocks":2`) {
		t.Fatalf("article: %s", message)
	}
	data, err := os.ReadFile(output)
	if err != nil || !strings.Contains(string(data), `class="article-pair"`) || !strings.Contains(string(data), `"data":[9]`) {
		t.Fatalf("unexpected report: %v %s", err, data)
	}
}
