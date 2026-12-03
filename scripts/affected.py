#!/usr/bin/env python3
"""What quick.sh must test: what changed since a commit, and what depends on it.

    scripts/affected.py BASE            since the merge base with BASE, also
                                        what is not committed
    scripts/affected.py --files FILE... as if only these had changed

It prints one thing on each line, as "KIND VALUE":
    full REASON     it cannot tell, so everything must be tested
    go PACKAGE      test and vet this Go package
    crate NAME      test this crate and run clippy on it
    layer yes       build the layer first, a crate's tests start it
    ignored FILE    no test uses this file
    left PACKAGE    not affected, so quick.sh leaves it out
"""
import json
import os
import posixpath
import re
import subprocess
import sys

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
GO = os.path.join(REPO, "go")
SYSTEMS = ["darwin", "windows", "linux"]
# Nothing is built from these, and no test reads them, unless it is in what
# the tests read (see reads()).
TEXTS = re.compile(r"^(docs/|README(_EN)?\.md$|CLAUDE\.md$|CHANGELOG(_RU)?\.md$)")
# Programs that tests start, though nothing imports them: the packages that
# use layertest build both, and the backend's tests start tailsocksd.
STARTED = ["cmd/tailsocksd", "cmd/tailsocks"]
LAYERTEST = "internal/layertest"
LAYER_CRATE = "tailsocks-backend"

# Files that tests and crates read from elsewhere in the repository with a
# path that this script cannot read in the code. A new one is a "full", until
# somebody adds it here: the file, and the prefixes that it reads.
COMPUTED = {
    "go/cmd/tailsocks/tun_test.go": ["go/internal/tunservice/"],
    "go/internal/doctor/doctor_test.go": ["i18n/"],
    "go/internal/protocol/protocol_test.go": ["schema/"],
    "go/internal/server/tailcat_test.go": ["go/cmd/tailsocks-cat/"],
    # These read only build/, which changes with patches/ and scripts/.
    "go/internal/layertest/layertest.go": [],
    "go/internal/server/server_test.go": [],
    "go/internal/tunmac/same_test.go": [],
    "go/internal/tunservice/procfs_test.go": [],
    # Wrong names of profiles, not files.
    "go/internal/tunmac/system_test.go": [],
    "go/internal/tunservice/system_linux_test.go": [],
    "crates/tailsocks-backend/tests/real.rs": [],
    "crates/tailsocks-app/src/i18n.rs": ["i18n/"],
    "crates/tailsocks-app/build.rs": ["packaging/icon/"],
    "crates/tailsocks-licenses/src/main.rs": ["Cargo.lock", "crates/"],
}


class Full(Exception):
    """Everything must be tested. The text says why."""


def out(*cmd, cwd=REPO, env=None):
    p = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, env=dict(os.environ, **env or {}))
    if p.returncode != 0:
        raise Full(f"{' '.join(cmd[:3])} failed: {p.stderr.strip()[:300]}")
    return p.stdout


def changed(base):
    """The changed files, and those Go files whose build constraint changed."""
    start = out("git", "merge-base", base, "HEAD").strip()
    files = out("git", "diff", "--name-only", "--no-renames", "-z", start).split("\0")
    new = out("git", "ls-files", "--others", "--exclude-standard", "-z").split("\0")
    diff = out("git", "diff", "--no-renames", "--no-ext-diff", "--unified=0", start, "--", "go")
    if re.search(r"^[-+]//\s?(go:build|\+build)", diff, re.M):
        raise Full("a Go build constraint changed")
    for f in filter(None, new):
        if f.endswith(".go") and re.search(r"^//\s?(go:build|\+build)", open(os.path.join(REPO, f)).read(), re.M):
            raise Full(f"{f} is new and has a Go build constraint")
    return sorted(set(filter(None, files + new)))


def packages():
    """The folder below go/ of each package, and the packages that it is made
    from, with its tests. Each system has files of its own, so all count."""
    deps, names = {}, {}
    module = out("go", "list", "-m", cwd=GO).strip()
    for system in SYSTEMS:
        text = out("go", "list", "-json=ImportPath,Dir,Imports,TestImports,XTestImports", "./...", cwd=GO, env={"GOOS": system})
        at, decoder = 0, json.JSONDecoder()
        while text[at:].strip():
            while text[at].isspace():
                at += 1
            p, at = decoder.raw_decode(text, at)
            name = p["ImportPath"].removeprefix(module + "/")
            names[posixpath.join("go", name)] = name
            direct, tests = deps.setdefault(name, (set(), set()))
            ours = lambda key: {i.removeprefix(module + "/") for i in p.get(key) or [] if i.startswith(module + "/")}
            direct |= ours("Imports")
            tests |= ours("TestImports") | ours("XTestImports")
    return names, deps


def crates():
    """The folder of each crate, and the crates of ours that it uses."""
    data = json.loads(out("cargo", "metadata", "--format-version=1", "--no-deps", "--locked", "--offline"))
    folders, deps = {}, {}
    for p in data["packages"]:
        folders[os.path.relpath(os.path.dirname(p["manifest_path"]), REPO).replace(os.sep, "/")] = p["name"]
        deps[p["name"]] = {d["name"] for d in p["dependencies"] if d.get("path")}
    return folders, deps


def closure(start, users):
    """start, and everything that uses something in it."""
    found, todo = set(), list(start)
    while todo:
        if (one := todo.pop()) not in found:
            found.add(one)
            todo += users(one)
    return found


def reads():
    """For each Go and Rust file, what it reads outside of its folder."""
    found = {}
    for path in out("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "go", "crates").split("\0"):
        if not path.endswith((".go", ".rs")) or not os.path.exists(os.path.join(REPO, path)):
            continue
        text = open(os.path.join(REPO, path), encoding="utf-8").read()
        if path.endswith(".go"):
            whole = re.findall(r'os\.(?:ReadFile|Open|ReadDir)\("(\.\./[^"]*)"\)', text)
            # "../" in one string with letters, or ".." as a part of a path.
            hidden = len(re.findall(r'\("\.\./[A-Za-z.]|"\.\.", "\.\."', text)) > len(whole)
        else:
            whole = re.findall(r'include(?:_str|_bytes)?!\(\s*"([^"]*)"', text)
            hidden = len(re.findall(r"include(?:_str|_bytes)?!\(", text)) > len(whole) or "CARGO_MANIFEST_DIR" in text or \
                path.endswith("/build.rs")
        if hidden and path not in COMPUTED:
            raise Full(f"{path} may read files that this script does not know, see COMPUTED in scripts/affected.py")
        here = posixpath.dirname(path)
        found[path] = [posixpath.normpath(posixpath.join(here, w)) for w in whole] + COMPUTED.get(path, [])
    return found


def within(path, folders):
    """The closest of these folders that has this file."""
    while path := posixpath.dirname(path):
        if path in folders:
            return folders[path]
    return None


def plan(files):
    names, go_deps = packages()
    folders, crate_deps = crates()
    read = reads()
    # Only a package's own tests use its _test.go files, and what they read.
    go, own, rust, ignored = set(), set(), set(), []
    for file in files:
        used = False
        for reader, prefixes in read.items():
            if any(file == p or p.endswith("/") and file.startswith(p) for p in prefixes):
                package, crate = within(reader, names), within(reader, folders)
                if not package and not crate:
                    raise Full(f"{reader} belongs to no package, and it reads {file}")
                used = True
                (own if reader.endswith("_test.go") else go).update({package} if package else set())
                rust |= {crate} if crate else set()
        if file in ("go/go.mod", "go/go.sum", "Cargo.lock") or file.endswith("Cargo.toml"):
            raise Full(f"{file} changed")
        if file.startswith("go/"):
            package = within(file, names)
            if not package:
                raise Full(f"{file} belongs to no Go package now")
            (own if file.endswith("_test.go") else go).add(package)
        elif file.startswith("crates/"):
            crate = within(file, folders)
            if not crate:
                raise Full(f"{file} belongs to no crate now")
            rust.add(crate)
        elif file.startswith(("i18n/", "packaging/icon/")) and used:
            pass
        elif TEXTS.match(file):
            if not used:
                ignored.append(file)
        else:
            raise Full(f"it cannot tell what {file} affects")

    imported = closure(go, lambda one: [p for p, (direct, _) in go_deps.items() if one in direct])
    # A test's imports count for its own package only, so they are not passed on.
    go = own | imported | {p for p, (_, tests) in go_deps.items() if tests & imported}
    started = imported & set(STARTED)
    if started:
        # What uses layertest also starts these programs.
        go |= closure([LAYERTEST], lambda one: [p for p, (direct, tests) in go_deps.items() if one in direct | tests])
    rust |= {LAYER_CRATE} if "cmd/tailsocksd" in started else set()
    rust = closure(rust, lambda one: [c for c, uses in crate_deps.items() if one in uses])
    for missing in set(STARTED + [LAYERTEST]) - set(go_deps) | {LAYER_CRATE} - set(crate_deps):
        raise Full(f"{missing} is gone, see scripts/affected.py")
    lines = [("go", p) for p in sorted(go)] + [("crate", c) for c in sorted(rust)]
    lines += [("layer", "yes")] if LAYER_CRATE in rust else []
    lines += [("ignored", f) for f in ignored]
    lines += [("left", "go/" + p) for p in sorted(set(go_deps) - go)]
    return lines + [("left", "crates/" + c) for c in sorted(set(crate_deps) - rust)]


def main():
    if len(sys.argv) < 2 or sys.argv[1] != "--files" and len(sys.argv) != 2:
        sys.exit(__doc__)
    try:
        lines = plan(sys.argv[2:] if sys.argv[1] == "--files" else changed(sys.argv[1]))
    except Full as why:
        lines = [("full", str(why).replace("\n", " "))]
    for kind, value in lines:
        print(kind, value)


main()
