"""S3 backend against moto's in-memory S3 (no network, no credentials)."""
import pytest

boto3 = pytest.importorskip("boto3")
moto = pytest.importorskip("moto")

from cloudsync.stores import LocalStore, S3Store  # noqa: E402
from cloudsync.sync import run_sync  # noqa: E402


@pytest.fixture
def s3(monkeypatch):
    for k, v in {"AWS_ACCESS_KEY_ID": "x", "AWS_SECRET_ACCESS_KEY": "x", "AWS_DEFAULT_REGION": "us-east-1"}.items():
        monkeypatch.setenv(k, v)
    with moto.mock_aws():
        client = boto3.client("s3")
        client.create_bucket(Bucket="src")
        client.create_bucket(Bucket="dst")
        yield client


def test_bucket_to_bucket_incremental(s3):
    src = S3Store("src", "data/", client=s3)
    dst = S3Store("dst", "backup", client=s3)
    src.put("a", b"1")
    src.put("x/b", b"2")
    s3.put_object(Bucket="src", Key="outside-prefix", Body=b"no")

    r = run_sync(src, dst)
    assert sorted(r.copied) == ["a", "x/b"]
    assert s3.get_object(Bucket="dst", Key="backup/x/b")["Body"].read() == b"2"

    assert run_sync(src, dst).copied == []
    src.put("a", b"changed")
    assert run_sync(src, dst).copied == ["a"]

    src.delete("x/b")
    assert run_sync(src, dst, delete=True).deleted == ["x/b"]
    with pytest.raises(KeyError):
        dst.get("x/b")


def test_s3_to_local_cross_provider(s3, tmp_path):
    src = S3Store("src", client=s3)
    src.put("k/v.txt", b"hello")
    dst = LocalStore(tmp_path)
    assert run_sync(src, dst).copied == ["k/v.txt"]
    assert run_sync(src, dst).copied == []
    assert (tmp_path / "k/v.txt").read_bytes() == b"hello"
