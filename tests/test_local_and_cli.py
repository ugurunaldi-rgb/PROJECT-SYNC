import os

import pytest

from cloudsync.cli import main
from cloudsync.stores import LocalStore, open_store


def write(root, rel, data):
    p = root / rel
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_bytes(data)
    return p


def test_local_store_roundtrip_and_prunes_dirs(tmp_path):
    s = LocalStore(tmp_path)
    s.put("x/y/z.txt", b"hi")
    assert [m.key for m in s.list()] == ["x/y/z.txt"]
    assert s.get("x/y/z.txt") == b"hi"
    s.delete("x/y/z.txt")
    assert list(s.list()) == [] and not (tmp_path / "x").exists()
    with pytest.raises(KeyError):
        s.get("missing")


def test_local_store_rejects_path_escape(tmp_path):
    with pytest.raises(ValueError):
        LocalStore(tmp_path / "root").put("../evil", b"x")


def test_open_store_schemes(tmp_path):
    assert isinstance(open_store(str(tmp_path)), LocalStore)
    assert isinstance(open_store(f"file://{tmp_path}"), LocalStore)
    with pytest.raises(ValueError):
        open_store("ftp://host/x")


def test_cli_end_to_end(tmp_path, capsys):
    src, dst = tmp_path / "src", tmp_path / "dst"
    write(src, "a.txt", b"1")
    f = write(src, "d/b.txt", b"2")

    assert main(["sync", str(src), str(dst)]) == 0
    assert (dst / "d/b.txt").read_bytes() == b"2"
    assert "2 copied" in capsys.readouterr().out

    assert main(["sync", str(src), str(dst)]) == 0
    assert "0 copied" in capsys.readouterr().out

    f.write_bytes(b"22")
    os.utime(f, ns=(1, 1))  # force a different mtime token
    (src / "a.txt").unlink()
    assert main(["sync", str(src), str(dst), "--delete", "--dry-run"]) == 0
    out = capsys.readouterr().out
    assert "1 to copy, 1 to delete" in out and (dst / "a.txt").exists()

    assert main(["sync", str(src), str(dst), "--delete", "-q"]) == 0
    assert (dst / "d/b.txt").read_bytes() == b"22" and not (dst / "a.txt").exists()


def test_cli_bad_uri_returns_2(tmp_path, capsys):
    assert main(["sync", "ftp://x/y", str(tmp_path)]) == 2
    assert "unsupported" in capsys.readouterr().err
