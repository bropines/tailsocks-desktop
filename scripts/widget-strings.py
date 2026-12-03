#!/usr/bin/env python3
"""Make the String Catalogs of the macOS widgets from i18n/*/widget.ftl.

    scripts/widget-strings.py          write them
    scripts/widget-strings.py --check  only say whether they are up to date

Localizable.xcstrings gets every message but those that only the app uses.
{ $name } becomes %@. AppShortcuts.xcstrings gets the phrases of Shortcuts
(widget-phrase-*), keyed by their English text, with @app as
${applicationName}; Intents.swift must have the same English phrases.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "packaging/macos/widgets/Shared"
# Ours, and Apple's names for them.
LANGUAGES = {"en": "en", "ru": "ru", "ja": "ja", "ko": "ko", "zh-CN": "zh-Hans", "zh-TW": "zh-Hant"}
APP_ONLY = {"widget-problem"}
VARIABLE = re.compile(r"\{ *\$[a-z_-]+ *\}")


def read(lang):
    messages = {}
    for line in (ROOT / "i18n" / lang / "widget.ftl").read_text(encoding="utf-8").splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        if line.startswith((" ", "\t")):
            sys.exit(f"{lang}/widget.ftl: a message must be one line: {line}")
        key, value = (part.strip() for part in line.split("=", 1))
        value = VARIABLE.sub("%@", value)
        if "{" in value or "}" in value:
            sys.exit(f"{lang}/widget.ftl: {key} has more than a variable")
        messages[key] = value.replace("@app", "${applicationName}") if key.startswith("widget-phrase-") else value
    return messages


def catalog(strings):
    return json.dumps({"sourceLanguage": "en", "strings": strings, "version": "1.0"},
                      ensure_ascii=False, indent=2, sort_keys=True) + "\n"


def unit(value):
    return {"stringUnit": {"state": "translated", "value": value}}


def build():
    all_ = {lang: read(lang) for lang in LANGUAGES}
    english = all_["en"]
    for lang, messages in all_.items():
        if messages.keys() != english.keys():
            sys.exit(f"{lang}/widget.ftl does not have the messages of English")
    localizable, shortcuts = {}, {}
    for key in english:
        if key in APP_ONLY:
            continue
        values = {apple: all_[lang][key] for lang, apple in LANGUAGES.items()}
        if key.startswith("widget-phrase-"):
            if any("${applicationName}" not in value for value in values.values()):
                sys.exit(f"{key} must have @app in every language")
            shortcuts[english[key]] = {"localizations": {lang: unit(v) for lang, v in values.items()}}
        else:
            localizable[key] = {"extractionState": "manual",
                                "localizations": {lang: unit(v) for lang, v in values.items()}}
    return {"Localizable.xcstrings": catalog(localizable), "AppShortcuts.xcstrings": catalog(shortcuts)}


def main():
    check = sys.argv[1:] == ["--check"]
    old = []
    for name, text in build().items():
        path = OUT / name
        if path.exists() and path.read_text(encoding="utf-8") == text:
            continue
        if check:
            old.append(name)
        else:
            path.write_text(text, encoding="utf-8")
    if old:
        sys.exit(f"Run scripts/widget-strings.py: {', '.join(old)} is not up to date")


if __name__ == "__main__":
    main()
