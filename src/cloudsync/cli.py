"""Command line interface: cloudsync sync SRC DST [options]."""
from __future__ import annotations

import argparse
import sys
from typing import Optional, Sequence

from . import __version__
from .stores import open_store
from .sync import run_sync


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="cloudsync", description="One-way incremental bucket sync.")
    p.add_argument("--version", action="version", version=f"cloudsync {__version__}")
    sub = p.add_subparsers(dest="command", required=True)

    s = sub.add_parser("sync", help="copy new/changed objects from SRC to DST")
    s.add_argument("src", help="source: s3://bucket/prefix, file:///path or a local path")
    s.add_argument("dst", help="destination, same formats as src")
    s.add_argument("--delete", action="store_true", help="delete destination objects missing in source")
    s.add_argument("--dry-run", action="store_true", help="show what would change, change nothing")
    s.add_argument("--exclude", action="append", default=[], metavar="GLOB", help="skip keys matching GLOB (repeatable)")
    s.add_argument("--src-endpoint", help="S3-compatible endpoint URL for the source")
    s.add_argument("--dst-endpoint", help="S3-compatible endpoint URL for the destination")
    s.add_argument("-q", "--quiet", action="store_true", help="only print the summary")
    return p


def main(argv: Optional[Sequence[str]] = None) -> int:
    args = build_parser().parse_args(argv)
    try:
        src = open_store(args.src, endpoint_url=args.src_endpoint)
        dst = open_store(args.dst, endpoint_url=args.dst_endpoint)
    except (ValueError, ImportError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2

    def on_event(action: str, key: str) -> None:
        if not args.quiet or action == "error":
            print(f"{action}: {key}")

    result = run_sync(src, dst, delete=args.delete, dry_run=args.dry_run, exclude=args.exclude, on_event=on_event)
    plan = result.plan
    if result.dry_run:
        print(f"dry run: {len(plan.copy)} to copy, {len(plan.delete)} to delete, {len(plan.skip)} unchanged")
    else:
        print(
            f"done: {len(result.copied)} copied ({result.bytes_copied} bytes), "
            f"{len(result.deleted)} deleted, {len(plan.skip)} unchanged, {len(result.errors)} errors"
        )
    for key, err in result.errors.items():
        print(f"  {key}: {err}", file=sys.stderr)
    return 0 if result.ok else 1


if __name__ == "__main__":
    sys.exit(main())
