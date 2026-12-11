"""One-way incremental sync engine.

Incremental state lives in the destination at MANIFEST_KEY. For every synced
key it stores the source change token and the destination change token seen
after the copy. An object is copied again only when:
  * it is missing in the destination,
  * its source token changed since the last sync, or
  * the destination copy was modified out of band.
Tokens are never compared across providers (S3 ETag vs. local mtime), so the
engine works between any two backends.
"""
from __future__ import annotations

import fnmatch
import json
from dataclasses import dataclass, field
from typing import Callable, Dict, List, Optional, Sequence, Tuple

from .stores import ObjectMeta, ObjectStore

MANIFEST_KEY = ".cloudsync/manifest.json"
MANIFEST_VERSION = 1


@dataclass
class SyncPlan:
    copy: List[Tuple[ObjectMeta, str]] = field(default_factory=list)  # (src meta, reason)
    delete: List[str] = field(default_factory=list)
    skip: List[str] = field(default_factory=list)
    src_tokens: Dict[str, str] = field(default_factory=dict)  # source snapshot used for the plan


@dataclass
class SyncResult:
    plan: SyncPlan
    copied: List[str] = field(default_factory=list)
    deleted: List[str] = field(default_factory=list)
    errors: Dict[str, str] = field(default_factory=dict)
    bytes_copied: int = 0
    dry_run: bool = False

    @property
    def ok(self) -> bool:
        return not self.errors


def _excluded(key: str, patterns: Sequence[str]) -> bool:
    return key.startswith(".cloudsync/") or any(fnmatch.fnmatchcase(key, p) for p in patterns)


def load_manifest(dst: ObjectStore) -> Dict[str, List[str]]:
    try:
        raw = json.loads(dst.get(MANIFEST_KEY))
    except KeyError:
        return {}
    except (ValueError, UnicodeDecodeError):
        return {}  # corrupt manifest -> fall back to full comparison
    if raw.get("version") != MANIFEST_VERSION:
        return {}
    return raw.get("objects", {})


def save_manifest(dst: ObjectStore, objects: Dict[str, List[str]]) -> None:
    body = json.dumps({"version": MANIFEST_VERSION, "objects": objects}, sort_keys=True, indent=1)
    dst.put(MANIFEST_KEY, body.encode())


def plan_sync(
    src: ObjectStore,
    dst: ObjectStore,
    *,
    delete: bool = False,
    exclude: Sequence[str] = (),
    manifest: Optional[Dict[str, List[str]]] = None,
) -> SyncPlan:
    if manifest is None:
        manifest = load_manifest(dst)
    src_objs = {m.key: m for m in src.list() if not _excluded(m.key, exclude)}
    dst_objs = {m.key: m for m in dst.list() if not _excluded(m.key, exclude)}

    plan = SyncPlan(src_tokens={k: m.etag for k, m in src_objs.items()})
    for key, s in sorted(src_objs.items()):
        d = dst_objs.get(key)
        rec = manifest.get(key)
        if d is None:
            plan.copy.append((s, "new"))
        elif rec is None:
            # Never synced by us: same token (same backend type) means identical.
            if d.size == s.size and d.etag == s.etag:
                plan.skip.append(key)
            else:
                plan.copy.append((s, "unknown"))
        elif rec[0] != s.etag:
            plan.copy.append((s, "changed"))
        elif rec[1] != d.etag or d.size != s.size:
            plan.copy.append((s, "dest-modified"))
        else:
            plan.skip.append(key)

    if delete:
        plan.delete = sorted(k for k in dst_objs if k not in src_objs)
    return plan


def run_sync(
    src: ObjectStore,
    dst: ObjectStore,
    *,
    delete: bool = False,
    dry_run: bool = False,
    exclude: Sequence[str] = (),
    on_event: Optional[Callable[[str, str], None]] = None,
) -> SyncResult:
    emit = on_event or (lambda action, key: None)
    manifest = load_manifest(dst)
    plan = plan_sync(src, dst, delete=delete, exclude=exclude, manifest=manifest)
    result = SyncResult(plan=plan, dry_run=dry_run)

    if dry_run:
        for meta, reason in plan.copy:
            emit(f"copy ({reason})", meta.key)
        for key in plan.delete:
            emit("delete", key)
        return result

    new_manifest = {k: list(v) for k, v in manifest.items()}
    for meta, reason in plan.copy:
        try:
            data = src.get(meta.key)
            dst.put(meta.key, data)
        except Exception as exc:  # keep going; report per-object failures
            result.errors[meta.key] = f"{type(exc).__name__}: {exc}"
            emit("error", meta.key)
            continue
        new_manifest[meta.key] = [meta.etag, ""]  # dest token filled in below
        result.copied.append(meta.key)
        result.bytes_copied += len(data)
        emit(f"copy ({reason})", meta.key)

    for key in plan.delete:
        try:
            dst.delete(key)
        except Exception as exc:
            result.errors[key] = f"{type(exc).__name__}: {exc}"
            emit("error", key)
            continue
        new_manifest.pop(key, None)
        result.deleted.append(key)
        emit("delete", key)

    # Refresh tokens: record dest tokens for everything now in sync, and
    # adopt pre-existing identical objects that were skipped.
    src_tokens = plan.src_tokens
    skipped = set(plan.skip)
    for d in dst.list():
        if _excluded(d.key, exclude):
            continue
        if d.key in new_manifest:
            new_manifest[d.key][1] = d.etag
        elif d.key in skipped and d.key in src_tokens:
            new_manifest[d.key] = [src_tokens[d.key], d.etag]
    # Forget keys that no longer exist in source or dest.
    new_manifest = {k: v for k, v in new_manifest.items() if v[1]}
    save_manifest(dst, new_manifest)
    return result
