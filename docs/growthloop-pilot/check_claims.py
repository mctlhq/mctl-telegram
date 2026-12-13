#!/usr/bin/env python3
"""Offline check: every <!-- claim:ID --> anchor in a pilot article has a manifest
entry, every manifest entry is anchored, qualified entries carry a qualification,
and no secret-shaped string appears. Stdlib only, no network.
Usage: python3 -I check_claims.py   (run from docs/growthloop-pilot)
Exit 0 = pass, 1 = findings (printed as JSON lines; matched values never echoed)."""
import json, re, sys
from pathlib import Path

PAIRS = [("articles/a-connect-telegram-read-only.md", "manifests/a.claims.json"),
         ("articles/b-mcp-tools-vs-ui-compatibility.md", "manifests/b.claims.json"),
         ("articles/c-secure-remote-telegram-mcp.md", "manifests/c.claims.json")]
SECRET = re.compile(r"(ghs_|ghp_|sk-[A-Za-z0-9]{16,}|AKIA[0-9A-Z]{12,}|eyJ[A-Za-z0-9_-]{20,}\.)")
ANCHOR = re.compile(r"<!-- claim:([A-Z]\d+) -->")
root = Path(__file__).parent
bad = []
def f(rule, where): bad.append({"rule": rule, "where": where})
for art, man in PAIRS:
    text = (root / art).read_text()
    m = json.loads((root / man).read_text())
    ids = {c["id"] for c in m["claims"]}
    anchors = set(ANCHOR.findall(text))
    for i in sorted(anchors - ids): f("anchor-without-manifest-entry", f"{art}:{i}")
    for i in sorted(ids - anchors): f("manifest-entry-without-anchor", f"{man}:{i}")
    for c in m["claims"]:
        if c["status"] not in ("supported", "qualified"): f("bad-status", f"{man}:{c['id']}")
        if c["status"] == "qualified" and not c.get("qualification"): f("qualified-without-text", f"{man}:{c['id']}")
        if not c.get("source") or not c.get("retrieved"): f("missing-source-or-date", f"{man}:{c['id']}")
        if c["source"].startswith("http://"): f("non-https-source", f"{man}:{c['id']}")
    if "DRAFT-NOT-APPROVED-FOR-PUBLICATION" not in text: f("missing-draft-status", art)
    if SECRET.search(text) or SECRET.search((root / man).read_text()): f("secret-shaped-string", art)
for b in bad: print(json.dumps(b))
print(json.dumps({"checked": len(PAIRS), "findings": len(bad)}))
sys.exit(1 if bad else 0)
