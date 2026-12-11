"""Storage backends. Each exposes a flat key -> bytes namespace."""
from __future__ import annotations

import hashlib
import os
from abc import ABC, abstractmethod
from dataclasses import dataclass
from pathlib import Path
from typing import Dict, Iterator
from urllib.parse import urlparse


@dataclass(frozen=True)
class ObjectMeta:
    key: str
    size: int
    etag: str  # opaque change token; only compared against itself across runs


class ObjectStore(ABC):
    @abstractmethod
    def list(self) -> Iterator[ObjectMeta]: ...

    @abstractmethod
    def get(self, key: str) -> bytes: ...

    @abstractmethod
    def put(self, key: str, data: bytes) -> None: ...

    @abstractmethod
    def delete(self, key: str) -> None: ...

    def exists(self, key: str) -> bool:
        try:
            self.get(key)
            return True
        except KeyError:
            return False


def _md5(data: bytes) -> str:
    return hashlib.md5(data, usedforsecurity=False).hexdigest()


class MemoryStore(ObjectStore):
    """In-process store, used for tests and dry experiments."""

    def __init__(self) -> None:
        self.objects: Dict[str, bytes] = {}

    def list(self):
        for key in sorted(self.objects):
            data = self.objects[key]
            yield ObjectMeta(key, len(data), _md5(data))

    def get(self, key):
        return self.objects[key]

    def put(self, key, data):
        self.objects[key] = bytes(data)

    def delete(self, key):
        self.objects.pop(key, None)


class LocalStore(ObjectStore):
    """A directory on disk acting as a bucket. Keys use '/' separators."""

    def __init__(self, root: str | os.PathLike) -> None:
        self.root = Path(root).resolve()
        self.root.mkdir(parents=True, exist_ok=True)

    def _path(self, key: str) -> Path:
        p = (self.root / key).resolve()
        if p != self.root and self.root not in p.parents:
            raise ValueError(f"key escapes store root: {key!r}")
        return p

    def list(self):
        for p in sorted(self.root.rglob("*")):
            if p.is_file():
                key = p.relative_to(self.root).as_posix()
                st = p.stat()
                # size+mtime is a cheap change token; avoids hashing every file.
                yield ObjectMeta(key, st.st_size, f"{st.st_size}-{st.st_mtime_ns}")

    def get(self, key):
        try:
            return self._path(key).read_bytes()
        except FileNotFoundError:
            raise KeyError(key) from None

    def put(self, key, data):
        p = self._path(key)
        p.parent.mkdir(parents=True, exist_ok=True)
        tmp = p.with_name(p.name + ".cloudsync-tmp")
        tmp.write_bytes(data)
        os.replace(tmp, p)

    def delete(self, key):
        p = self._path(key)
        p.unlink(missing_ok=True)
        # prune empty parent dirs up to root
        for parent in p.parents:
            if parent == self.root or any(parent.iterdir()):
                break
            parent.rmdir()


class S3Store(ObjectStore):
    """Amazon S3 or any S3-compatible endpoint (MinIO, R2, Wasabi...)."""

    def __init__(self, bucket: str, prefix: str = "", client=None, endpoint_url: str | None = None) -> None:
        if client is None:
            import boto3  # optional dependency

            client = boto3.client("s3", endpoint_url=endpoint_url)
        self.client = client
        self.bucket = bucket
        self.prefix = prefix.strip("/") + "/" if prefix.strip("/") else ""

    def list(self):
        paginator = self.client.get_paginator("list_objects_v2")
        for page in paginator.paginate(Bucket=self.bucket, Prefix=self.prefix):
            for obj in page.get("Contents", []):
                key = obj["Key"][len(self.prefix):]
                if key and not key.endswith("/"):
                    yield ObjectMeta(key, obj["Size"], obj["ETag"].strip('"'))

    def get(self, key):
        try:
            return self.client.get_object(Bucket=self.bucket, Key=self.prefix + key)["Body"].read()
        except self.client.exceptions.NoSuchKey:
            raise KeyError(key) from None

    def put(self, key, data):
        self.client.put_object(Bucket=self.bucket, Key=self.prefix + key, Body=data)

    def delete(self, key):
        self.client.delete_object(Bucket=self.bucket, Key=self.prefix + key)


def open_store(uri: str, endpoint_url: str | None = None) -> ObjectStore:
    """Open a store from a URI: s3://bucket/prefix, file:///path or a plain path."""
    parsed = urlparse(uri)
    if parsed.scheme == "s3":
        if not parsed.netloc:
            raise ValueError(f"missing bucket in {uri!r}")
        return S3Store(parsed.netloc, parsed.path, endpoint_url=endpoint_url)
    if parsed.scheme == "file":
        return LocalStore(parsed.path)
    if parsed.scheme == "" or len(parsed.scheme) == 1:  # plain path or Windows drive
        return LocalStore(uri)
    raise ValueError(f"unsupported store scheme: {parsed.scheme!r}")
