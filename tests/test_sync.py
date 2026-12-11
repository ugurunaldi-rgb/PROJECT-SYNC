from cloudsync.stores import MemoryStore, ObjectStore
from cloudsync.sync import MANIFEST_KEY, plan_sync, run_sync


def make(**objs):
    s = MemoryStore()
    for k, v in objs.items():
        s.put(k.replace("__", "/"), v)
    return s


class CountingStore(MemoryStore):
    def __init__(self):
        super().__init__()
        self.puts = []

    def put(self, key, data):
        self.puts.append(key)
        super().put(key, data)


def test_initial_sync_copies_everything():
    src = make(a=b"1", dir__b=b"22")
    dst = MemoryStore()
    r = run_sync(src, dst)
    assert r.ok and sorted(r.copied) == ["a", "dir/b"]
    assert dst.objects["dir/b"] == b"22"
    assert r.bytes_copied == 3
    assert MANIFEST_KEY in dst.objects


def test_second_run_is_noop():
    src, dst = make(a=b"1", b=b"2"), CountingStore()
    run_sync(src, dst)
    dst.puts.clear()
    r = run_sync(src, dst)
    assert r.copied == [] and sorted(r.plan.skip) == ["a", "b"]
    assert dst.puts == [MANIFEST_KEY]  # only the manifest is rewritten


def test_only_changed_and_new_objects_are_copied():
    src, dst = make(a=b"1", b=b"2"), MemoryStore()
    run_sync(src, dst)
    src.put("b", b"changed")
    src.put("c", b"new")
    r = run_sync(src, dst)
    reasons = {m.key: why for m, why in r.plan.copy}
    assert reasons == {"b": "changed", "c": "new"}
    assert dst.objects["b"] == b"changed"


def test_dest_modified_out_of_band_is_restored():
    src, dst = make(a=b"1"), MemoryStore()
    run_sync(src, dst)
    dst.put("a", b"tampered")
    r = run_sync(src, dst)
    assert [why for _, why in r.plan.copy] == ["dest-modified"]
    assert dst.objects["a"] == b"1"


def test_dest_deleted_out_of_band_is_restored():
    src, dst = make(a=b"1"), MemoryStore()
    run_sync(src, dst)
    dst.delete("a")
    r = run_sync(src, dst)
    assert r.copied == ["a"]


def test_extra_dest_objects_kept_without_delete_flag():
    src, dst = make(a=b"1"), make(extra=b"x")
    r = run_sync(src, dst)
    assert r.deleted == [] and "extra" in dst.objects


def test_delete_flag_removes_extra_objects():
    src, dst = make(a=b"1", b=b"2"), MemoryStore()
    run_sync(src, dst)
    src.delete("b")
    r = run_sync(src, dst, delete=True)
    assert r.deleted == ["b"] and "b" not in dst.objects
    assert MANIFEST_KEY in dst.objects  # manifest is never deleted


def test_dry_run_changes_nothing():
    src, dst = make(a=b"1"), make(old=b"x")
    r = run_sync(src, dst, delete=True, dry_run=True)
    assert [m.key for m, _ in r.plan.copy] == ["a"] and r.plan.delete == ["old"]
    assert dst.objects == {"old": b"x"}


def test_exclude_patterns():
    src = make(keep=b"1", **{"tmp__x.log": b"2"})
    dst = make(**{"tmp__y.log": b"3"})
    r = run_sync(src, dst, exclude=["tmp/*"], delete=True)
    assert r.copied == ["keep"] and r.deleted == []
    assert "tmp/y.log" in dst.objects and "tmp/x.log" not in dst.objects


def test_identical_preexisting_objects_are_adopted_not_copied():
    src, dst = make(a=b"same"), make(a=b"same")
    r = run_sync(src, dst)
    assert r.copied == [] and r.plan.skip == ["a"]
    # adopted into the manifest, so a later change is detected
    src.put("a", b"new")
    assert [why for _, why in plan_sync(src, dst).copy] == ["changed"]


def test_corrupt_manifest_falls_back_to_comparison():
    src, dst = make(a=b"1"), MemoryStore()
    run_sync(src, dst)
    dst.put(MANIFEST_KEY, b"{not json")
    r = run_sync(src, dst)
    assert r.ok and r.copied == []


class FlakyStore(MemoryStore):
    def put(self, key, data):
        if key == "bad":
            raise IOError("boom")
        super().put(key, data)


def test_per_object_errors_do_not_stop_sync_and_are_retried():
    src, dst = make(good=b"1", bad=b"2"), FlakyStore()
    r = run_sync(src, dst)
    assert not r.ok and "bad" in r.errors and r.copied == ["good"]
    r2 = run_sync(src, dst)
    assert [m.key for m, _ in r2.plan.copy] == ["bad"]  # retried, good is not


def test_source_never_written():
    class ReadOnly(MemoryStore):
        def put(self, key, data):
            raise AssertionError("source written")

        def delete(self, key):
            raise AssertionError("source deleted")

    src = ReadOnly()
    src.objects["a"] = b"1"
    assert run_sync(src, MemoryStore(), delete=True).ok
