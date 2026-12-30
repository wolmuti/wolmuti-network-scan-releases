#!/usr/bin/env python3
"""Joins the licence in every language into one file. usage: licence.py OUT"""
import pathlib, sys
legal = pathlib.Path(__file__).parent.parent / "legal"
names = {"it": "ITALIANO", "en": "ENGLISH", "fr": "FRANÇAIS", "pt": "PORTUGUÊS", "es": "ESPAÑOL"}
line = "=" * 70
parts = [f"{line}\n{n}\n{line}\n\n{(legal / (l + '.txt')).read_text('utf-8').strip()}\n" for l, n in names.items()]
pathlib.Path(sys.argv[1]).write_text("\n\n".join(parts), "utf-8")
