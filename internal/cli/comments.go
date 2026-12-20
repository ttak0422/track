package cli

import (
	"flag"

	"github.com/ttak0422/track/internal/track/comments"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/vaultfile"
)

func cmdComment(args []string) int {
	if len(args) == 0 {
		return fail("comment requires list, add, reply, resolve, reopen or reattach")
	}
	fs := flag.NewFlagSet("comment", flag.ContinueOnError)
	id := fs.Int64("id", 0, "note ID")
	path := fs.String("path", "", "note path")
	start := fs.Int("start", -1, "inclusive UTF-8 byte offset")
	end := fs.Int("end", -1, "exclusive UTF-8 byte offset")
	thread := fs.String("thread", "", "thread ID")
	body := fs.String("body", "", "message")
	expect := fs.Int("expect", -1, "expected revision")
	op := fs.String("operation", "", "stable operation ID for retries")
	etag := fs.String("etag", "", "expected note etag")
	if code, ok := parseArgs(fs, args[1:]); !ok {
		return code
	}
	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()
	name, err := resolveExistingNotePath(cfg, s, *id, "", *path)
	if err != nil {
		return fail("%v", err)
	}
	n, err := note.IDFromPath(name)
	if err != nil {
		return fail("%v", err)
	}
	var req *comments.Change
	if args[0] != "list" {
		if err := s.RequireMetadata(n, cfg.MetadataPath(n)); err != nil {
			return fail("%v", err)
		}
		if *expect < 0 {
			return fail("--expect revision required")
		}
		if args[0] != "add" && *thread == "" {
			return fail("--thread required")
		}
		req = &comments.Change{Revision: *expect, ID: *thread, Body: *body, Operation: *op}
		switch args[0] {
		case "add", "reattach":
			if args[0] == "add" && *thread != "" {
				return fail("add creates a new thread")
			}
			raw, err := vaultfile.Read(name)
			if err != nil {
				return fail("%v", err)
			}
			p, err := comments.Select(raw, *start, *end)
			if err != nil {
				return fail("invalid UTF-8 selection")
			}
			if *etag != "" && p.ETag != *etag {
				return fail("note changed on disk")
			}
			req.Passage = &p
		case "resolve", "reopen":
			resolved := args[0] == "resolve"
			req.Resolved = &resolved
		case "reply":
		default:
			return fail("unknown comment action")
		}
	}
	out, err := comments.Access(cfg.VaultDir, name, n, req)
	if err != nil {
		return fail("%v", err)
	}
	return emit(out)
}
