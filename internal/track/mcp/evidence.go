package mcp

import (
	"context"
	"errors"

	"github.com/ttak0422/track/internal/track/provenance"
)

type documentArgs struct {
	NoteID  int64  `json:"note_id"`
	Version string `json:"version,omitempty" jsonschema:"Saved version ID from inspect_note. Omit for the working copy."`
}

type evidence struct {
	NoteID      int64    `json:"note_id"`
	Title       string   `json:"title"`
	Flags       []string `json:"flags,omitempty"`
	Version     string   `json:"version,omitempty"`
	Pinned      bool     `json:"pinned"`
	ContentHash string   `json:"content_hash"`
}

func (v *vault) document(args documentArgs) (*provenance.Document, evidence, error) {
	d, err := provenance.ReadDocument(v.root, v.cfg, provenance.Reference{NoteID: args.NoteID, Version: args.Version})
	if err != nil {
		return nil, evidence{}, errors.New("note or requested version is missing, unreadable or invalid in this vault")
	}
	return d, evidence{
		NoteID: d.NoteID, Title: d.Title, Flags: d.Flags, Version: d.Version,
		Pinned: d.Version != "", ContentHash: d.ContentHash,
	}, nil
}

type inspectArgs struct {
	documentArgs
	Limit         int `json:"limit,omitempty" jsonschema:"Maximum entries per list, 1 to 50 (default 10)."`
	HeadingOffset int `json:"heading_offset,omitempty" jsonschema:"Headings to skip in document order."`
	VersionOffset int `json:"version_offset,omitempty" jsonschema:"Saved versions to skip in version ID order."`
}

type inspection struct {
	evidence
	LineCount         int                         `json:"line_count"`
	Headings          []provenance.Section        `json:"headings"`
	HeadingsTruncated bool                        `json:"headings_truncated"`
	Versions          []provenance.VersionSummary `json:"versions"`
	VersionsTruncated bool                        `json:"versions_truncated"`
}

func (v *vault) inspect(ctx context.Context, args inspectArgs) (inspection, error) {
	limit, err := pageSize(args.Limit)
	if err != nil {
		return inspection{}, err
	}
	d, info, err := v.document(args.documentArgs)
	if err != nil {
		return inspection{}, err
	}
	versions, more, err := d.Versions(ctx, args.VersionOffset, limit)
	if err != nil {
		return inspection{}, errors.New("could not verify the saved versions of this note")
	}
	sections, lines := provenance.Outline(d.Body)
	sections = sections[min(args.HeadingOffset, len(sections)):]
	return inspection{
		evidence: info, LineCount: lines,
		Headings: sections[:min(limit, len(sections))], HeadingsTruncated: len(sections) > limit,
		Versions: versions, VersionsTruncated: more,
	}, nil
}

type citeArgs struct {
	documentArgs
	provenance.Position
	ExpectedContentHash string `json:"expected_content_hash,omitempty" jsonschema:"Require the full body hash returned by inspect_note to guard against edits."`
}

type citation struct {
	evidence
	provenance.Selection
}

func (v *vault) cite(_ context.Context, args citeArgs) (citation, error) {
	d, info, err := v.document(args.documentArgs)
	if err != nil {
		return citation{}, err
	}
	if args.ExpectedContentHash != "" && args.ExpectedContentHash != d.ContentHash {
		return citation{}, errors.New("content_changed: the body hash differs. Run inspect_note again before citing")
	}
	sel, err := provenance.Select(d.Body, args.Position)
	if err != nil {
		return citation{}, err
	}
	if len(sel.Body) > 64<<10 {
		return citation{}, errors.New("citation exceeds 64 KiB. Request a narrower line range")
	}
	return citation{evidence: info, Selection: sel}, nil
}
