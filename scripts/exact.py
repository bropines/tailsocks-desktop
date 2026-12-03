#!/usr/bin/env python3
"""Count the hunks of a unified diff that do not sit exactly where they say.

    exact.py PATCH TREE      (paths in the patch lose their first part, as -p1)

For each hunk the old lines (context and removed) must be in the file at the
line that the hunk header names. It prints one line for each hunk that is
somewhere else or nowhere, and exits 1 if there is one. Apple's patch 2.0
places such hunks without a word, also with -F0, so "patch -F0" alone does
not show that a patch fits without an offset.
"""
import os
import re
import sys

patch, tree = sys.argv[1], sys.argv[2]
bad = 0
lines = open(patch, encoding="utf-8", errors="surrogateescape").read().split("\n")
i, target, old_name = 0, None, None
while i < len(lines):
    ln = lines[i]
    if ln.startswith("--- "):
        old_name = ln[4:].split("\t")[0]
    elif ln.startswith("+++ "):
        target = ln[4:].split("\t")[0].split("/", 1)[1]
    elif ln.startswith("@@ "):
        m = re.match(r"@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@", ln)
        start, n_old = int(m.group(1)), int(m.group(2) or 1)
        n_new = int(m.group(4) or 1)
        old, seen_old, seen_new = [], 0, 0
        i += 1
        while i < len(lines) and (seen_old < n_old or seen_new < n_new):
            h = lines[i]
            if h.startswith("\\"):
                i += 1
                continue
            if h[:1] in (" ", ""):
                old.append(h[1:]); seen_old += 1; seen_new += 1
            elif h[0] == "-":
                old.append(h[1:]); seen_old += 1
            elif h[0] == "+":
                seen_new += 1
            i += 1
        if old_name == "/dev/null" or (start == 0 and n_old == 0):  # a new file; "diff -N" names it
            if os.path.exists(os.path.join(tree, target)):
                print(f"{target}: the patch creates it, but it is there"); bad += 1
            continue
        try:
            have = open(os.path.join(tree, target), encoding="utf-8", errors="surrogateescape").read().split("\n")
        except FileNotFoundError:
            print(f"{target}: no such file"); bad += 1
            continue
        if have[start - 1:start - 1 + len(old)] != old:
            print(f"{target}: the hunk for line {start} is not at line {start}"); bad += 1
        continue
    i += 1
sys.exit(1 if bad else 0)
