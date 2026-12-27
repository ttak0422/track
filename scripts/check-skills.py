#!/usr/bin/env python3
"""Verify the exported plugin and rehearse its v1 workflows in a private vault."""
import argparse
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path


def files(root):
    return {p.relative_to(root): p.read_bytes() for p in root.rglob("*") if p.is_file()}


def check_plugin(root):
    plugin = root / "plugins/track"
    source = plugin / "skills"
    names = sorted(p.parent.name for p in source.glob("*/SKILL.md"))
    assert names and len(names) == len(list(source.iterdir()))
    for name in names:
        skill = source / name
        assert f"\nname: {name}\n" in (skill / "SKILL.md").read_text()
        for doc in skill.rglob("*.md"):
            for link in re.findall(r"\]\(([^#:)]+\.md)(?:#[^)]*)?\)", doc.read_text()):
                target = (doc.parent / link).resolve()
                assert target.is_file() and skill in target.parents, (doc, link)
    claude = json.loads((plugin / ".claude-plugin/plugin.json").read_text())
    codex = json.loads((plugin / ".codex-plugin/plugin.json").read_text())
    [cc] = json.loads((root / ".claude-plugin/marketplace.json").read_text())["plugins"]
    [cx] = json.loads((root / ".agents/plugins/marketplace.json").read_text())["plugins"]
    assert cc["name"] == cx["name"] == claude["name"] == codex["name"] == "track"
    assert cc["source"] == cx["source"]["path"] == "./plugins/track"
    assert cc["version"] == claude["version"] == codex["version"]
    assert cc["skills"] == claude["skills"] == codex["skills"] == "./skills/"
    for prompt in codex["interface"]["defaultPrompt"]:
        for name in re.findall(r"\$([a-z0-9-]+)", prompt):
            assert name in names, prompt
    return names, files(source)


def check_cli(binary, tmp, names, expected):
    vault = tmp / "vault"
    config = tmp / "config.yml"
    cache = tmp / "cache"
    env = dict(HOME=str(tmp), TMPDIR=str(tmp), PATH=os.environ["PATH"],
               TRACK_CONFIG=str(config), TRACK_VAULT=str(vault), TRACK_CACHE_DIR=str(cache))

    def run(*args, status=0):
        result = subprocess.run([binary, *args], cwd=tmp, env=env, input=b"", capture_output=True)
        assert result.returncode == status, (args, result.stdout, result.stderr)
        return json.loads(result.stdout)

    config.write_text("invalid: [")
    assert run("skills") == {"skills": names}
    assert run("skills", "--out", "bundle") == {"skills": names, "out": "bundle"}
    dest = tmp / "bundle"
    assert files(dest) == expected
    (dest / "track/SKILL.md").write_text("local edit")
    for args in [("--out", "bundle"), ("--out=",), ("extra",), ("--unknown",)]:
        assert run("skills", *args, status=1)["error"]
    assert (dest / "track/SKILL.md").read_text() == "local edit"
    assert not vault.exists() and not cache.exists()

    config.write_text("")
    run("init")
    asset = run("asset", "import", write_svg(tmp))
    assert asset["ref"] == "../assets/chart.svg" and asset["vault_ref"] == "assets/chart.svg"
    evidence = run("new", "--id", "511", "--kind", "record", "--title", "Evidence", "--body", "検証結果")
    assert Path(evidence["path"]) == vault / "record/511.md"
    existing = run("open", "--title", "Evidence", "--body", "")
    assert not existing["created"] and existing["path"] == evidence["path"]
    page = run("open", "--title", "Decision", "--body", f"[[Evidence]]\n\n![Chart]({asset['ref']})")
    assert page["created"] and Path(page["path"]).parent == vault / "page"
    version = run("source", "save", "--id", "511", "--source", "https://example.org",
                  "--format", "text/plain", "--at", "2026-01-01T00:00:00Z")["record"]
    cite = run("cite", "--id", str(version["note_id"]), "--version", version["version"])
    assert cite["pinned"] and cite["body"] == "検証結果\n"
    result = run("comment", "add", "--id", "511", "--expect", "0", "--operation", "test",
                 "--start", "0", "--end", "6", "--etag", cite["content_hash"][:32], "--body", "Review")
    assert result["threads"][0]["passage"]["quote"] == "検証"

    # A source can refer to a page before it exists. Resolution of the new
    # title alone says nothing about the coverage of incoming links.
    run("new", "--id", "521", "--title", "Plan", "--body", "[[Later]]")
    run("new", "--id", "522", "--title", "Later", "--body", "## Result\n\nReady ^ready")
    assert run("resolve", "--term", "Later")["note_id"] == 522
    assert run("cite", "--id", "521")["body"] == "[[Later]]\n"
    report = run("reindex", "--full")
    assert not report.get("skipped") and not report.get("read_state", {}).get("partial")
    before = files(vault)
    assert [hit["note_id"] for hit in run("backlinks", "--id", "522")["backlinks"]] == [521]
    assert run("cite", "--id", "522", "--block", "ready")["start_line"] == 3
    assert run("comment", "list", "--id", "511")["revision"] == 1
    assert run("cite", "--id", "511", "--version", version["version"])["pinned"]
    assert files(vault) == before


def write_svg(tmp):
    chart = tmp / "chart.svg"
    chart.write_text('<svg xmlns="http://www.w3.org/2000/svg"/>')
    return chart


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--package", type=Path)
    options = parser.parse_args()
    names, expected = check_plugin(options.root.resolve())
    if options.package:
        assert files(options.package) == expected, "Nix and plugin files differ"
    with tempfile.TemporaryDirectory() as tmp:
        check_cli(options.binary.resolve(), Path(tmp).resolve(), names, expected)
    print(f"Verified {len(names)} skills, export safety and Track v1 workflows")
