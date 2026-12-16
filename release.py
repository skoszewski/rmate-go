#!/usr/bin/env python3
# Created by Claude Agent using release skill.
#
# (C) 2026 Sławomir Koszewski
#
# License: MIT (https://opensource.org/license/mit)
"""Release the newest entry of CHANGELOG.md: commit it and, with --push, publish it."""

import datetime
import importlib.util
import pathlib
import sys

sys.dont_write_bytecode = True

from lib import release
from lib.release import (
    CHANGELOG,
    DATE_FORMAT,
    apply,
    entry,
    fail,
    git,
    read,
    read_lines,
    tag_name,
)

#: The modules of the package that are present, each adding a companion changelog to a release.
MODULES = []
if importlib.util.find_spec("lib.release.debian"):
    from lib.release import debian

    MODULES.append(debian.Debian())


def main():
    """Check the newest entry, then commit, tag and push it as the options ask."""
    args = release.arguments(MODULES)

    top = read("rev-parse", "--show-toplevel")
    if not top:
        fail("not in a Git repository")
    root = release.ROOT = pathlib.Path(top)

    # The changelogs kept in step with CHANGELOG.md.
    companions = [module.companion(args) for module in MODULES]
    companions = [companion for companion in companions if companion]

    lines = read_lines(CHANGELOG)
    newest = entry(lines, 0)
    if newest is None:
        fail(f'{root / CHANGELOG} has no "## x.y.z" entry')
    version, date, summary = newest
    tag = tag_name(version)
    if summary is None:
        fail(
            f"put a summary paragraph between blank lines right after the newest heading of {root / CHANGELOG}"
        )
    for companion in companions:
        companion.check(version, summary)

    if read("rev-parse", "-q", "--verify", f"refs/tags/{tag}"):
        fail(f"tag {tag} exists; add a new CHANGELOG.md entry first")

    # The release commit of an entry is a commit whose message is the entry's joined summary.
    committed = summary in read("log", "--format=%s").split("\n")
    dirty = read("status", "--porcelain") != ""
    if committed and dirty:
        fail(f"{tag} is released; add a new CHANGELOG.md entry for the changes")
    if committed and not args.push:
        fail(
            f"{tag} is released; add a new CHANGELOG.md entry, or publish it with --push"
        )
    if not committed and not dirty:
        fail(f"nothing to commit for {tag}")

    if not committed:
        # Date the heading of an entry that has no date.
        if date is None:
            now = datetime.datetime.now().astimezone()
            start = next(
                number for number, line in enumerate(lines) if line.startswith("## ")
            )
            heading = lines[start].removesuffix("\r")
            dated = f"{heading} - {now.strftime(DATE_FORMAT)}"
            lines[start] = dated + lines[start][len(heading) :]
            changes = [(CHANGELOG, f"# {CHANGELOG}: {dated}", lines)]
            changes += [companion.stamp(now) for companion in companions]
            apply(changes)
        git("add", "-A")
        git("commit", "-m", summary)
    if args.push and args.no_tag:
        git("push", "origin", "main")
    elif args.push:
        git("tag", tag)
        git("push", "--atomic", "origin", "main", tag)
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except release.Failure as error:
        fail(str(error))
