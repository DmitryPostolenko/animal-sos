#!/usr/bin/env python3
"""Export approved pilot policies and check the API revisions."""

import argparse
import json
import re
import sys
import unicodedata
from pathlib import Path
from tempfile import TemporaryDirectory

EDITIONS = {
    "en": ("Version", ("Terms of use", "Privacy notice", "Community rules")),
    "bg": ("Версия", ("Условия за ползване", "Уведомление за поверителност", "Правила на общността")),
    "uk": ("Версія", ("Умови користування", "Повідомлення про конфіденційність", "Правила спільноти")),
    "ru": ("Версия", ("Условия использования", "Уведомление о конфиденциальности", "Правила сообщества")),
}
DOCUMENTS = {
    "terms": ("terms.txt", "terms_version"),
    "privacy": ("privacy.txt", "privacy_version"),
    "communityRules": ("community-rules.txt", "ugc_rules_version"),
}
VERSION = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{0,79}")


def valid_version(value):
    return VERSION.fullmatch(value) and not value.lower().startswith(("draft", "demo"))


def plain_text(lines):
    result = []
    for line in lines:
        line = re.sub(r"^#{1,6} +", "", line)
        line = re.sub(r"\[([^\]\n]+)\]\(([^)\n]+)\)", r"\1 (\2)", line)
        line = line.replace("**", "")
        if line.startswith("|") and line.endswith("|"):
            cells = [cell.strip() for cell in line[1:-1].split("|")]
            if all(re.fullmatch(r":?-{3,}:?", cell) for cell in cells):
                continue
            line = " — ".join(cells)
        result.append(line)
    return "\n".join(result).strip() + "\n"


def read_edition(path, version_label, headings):
    text = path.read_text(encoding="utf-8")
    if "{{" in text or "}}" in text:
        raise ValueError(f"{path.name} contains unresolved placeholders")
    if any(unicodedata.category(char) == "Cc" and char not in "\r\n\t" for char in text):
        raise ValueError(f"{path.name} contains invalid control characters")
    lines = text.splitlines()
    starts = [index for index, line in enumerate(lines) if line.startswith("## ")]
    titles = tuple(lines[index][3:].strip().casefold() for index in starts)
    if titles != tuple(heading.casefold() for heading in headings):
        raise ValueError(f"{path.name} needs the three document headings in template order")
    preamble = lines[:starts[0]]
    versions = {}
    documents = {}
    for key, start, end in zip(DOCUMENTS, starts, [*starts[1:], len(lines)]):
        source = lines[start:end]
        body = [line.strip() for line in source[1:] if line.strip()]
        marker = re.fullmatch(
            rf"{re.escape(version_label)}\s*[:—]\s*(\S+)",
            body[0] if body else "",
            flags=re.IGNORECASE,
        )
        revision = marker.group(1) if marker else ""
        if not valid_version(revision):
            raise ValueError(f"{path.name} has an invalid or missing {key} revision")
        versions[key] = revision
        rendered = plain_text([*preamble, *source])
        has_content = any(char.isalnum() for char in plain_text(body[1:]))
        if not has_content or len(rendered.encode("utf-8")) > 96_000:
            raise ValueError(f"{path.name} has empty or oversized {key} text")
        documents[DOCUMENTS[key][0]] = rendered
    return versions, documents


def export(source, output):
    if output.exists() or output.is_symlink():
        raise ValueError("choose a new output directory")
    exported = {}
    revisions = None
    for locale, (version_label, headings) in EDITIONS.items():
        versions, documents = read_edition(source / f"{locale}.md", version_label, headings)
        if revisions is not None and revisions != versions:
            raise ValueError(f"{locale}.md has different policy revisions")
        revisions = versions
        exported[locale] = documents
    with TemporaryDirectory(dir=output.parent, prefix=".pilot-policies-") as scratch:
        staging = Path(scratch) / "policies"
        staging.mkdir()
        for locale, documents in exported.items():
            directory = staging / locale
            directory.mkdir()
            for filename, text in documents.items():
                (directory / filename).write_text(text, encoding="utf-8")
        manifest = "".join(f"{key}={revision}\n" for key, revision in revisions.items())
        (staging / "versions.properties").write_text(manifest, encoding="utf-8")
        staging.rename(output)


def verify(directory):
    versions = {}
    for line in (directory / "versions.properties").read_text(encoding="utf-8").splitlines():
        key, _, value = line.partition("=")
        if key in versions or key not in DOCUMENTS or not valid_version(value):
            raise ValueError("invalid policy versions.properties")
        versions[key] = value
    if versions.keys() != DOCUMENTS.keys():
        raise ValueError("versions.properties must contain all three revisions")
    config = json.load(sys.stdin)
    if not isinstance(config, dict):
        raise ValueError("expected the API configuration object")
    mismatched = [field for key, (_, field) in DOCUMENTS.items() if config.get(field) != versions[key]]
    if mismatched:
        raise ValueError("API policy revisions differ for " + ", ".join(mismatched))
    print("All three API policy revisions match the export.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    exporter = commands.add_parser("export", help="export approved EN/BG/UK/RU Markdown")
    exporter.add_argument("source", type=Path)
    exporter.add_argument("output", type=Path)
    verifier = commands.add_parser("verify", help="read /api/v1/config JSON from stdin")
    verifier.add_argument("directory", type=Path)
    args = parser.parse_args()
    try:
        if args.command == "export":
            export(args.source, args.output)
        else:
            verify(args.directory)
    except (ValueError, OSError) as error:
        parser.exit(1, f"{parser.prog}: {error}\n")


if __name__ == "__main__":
    main()
