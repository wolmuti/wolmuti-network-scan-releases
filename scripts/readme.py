#!/usr/bin/env python3
"""Writes the first steps of a package in every language. usage: readme.py VERSION windows|linux|macos"""
import json, pathlib, sys
version, system = sys.argv[1:]
texts = json.loads((pathlib.Path(__file__).parent / "packaging/readme.json").read_text("utf-8"))
out = [f"Wolmuti Network Scan {version} - BETA", "=" * 60, ""]
for t in texts:
    out += [t["language"], "-" * len(t["language"]), *t["intro"], "", *t[system], "", *t["end"], "", ""]
sys.stdout.buffer.write("\r\n".join(out).encode("utf-8-sig"))
