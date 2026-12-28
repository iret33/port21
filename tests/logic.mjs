import test from "node:test";
import assert from "node:assert/strict";
import { join, unique, sorted, bytes } from "../logic.ts";
test("names", () => {
  for (const n of ["..", ".", "../b", "b/a", "", "a\\b"])
    assert.throws(() => join(".", n));
  assert.equal(join(".", "🦋.txt"), "🦋.txt");
  assert.equal(unique(".env", [".env"]), ".env 2");
  assert.equal(unique("A.txt", ["a.TXT", "A 2.txt"]), "A 3.txt");
});
test("browser", () => {
  assert.equal(bytes(1024 ** 3), "1.0 GB");
  assert.deepEqual(
    sorted(
      [{ Name: ".a" }, { Name: "x" }, { Dir: true, Name: "y" }],
      "",
      false,
      "Name",
      true,
    ).map((x) => x.Name),
    ["y", "x"],
  );
});
import { compare } from "../logic.ts";
test("folder comparison", () => {
  const one = { Name: "one", Size: 2 };
  assert.deepEqual(
    compare(
      [one, { Name: "two" }],
      [{ ...one, Size: 4 }, { Name: "three" }],
    ).map((v) => v.reason),
    ["Different sizes", "First only", "Second only"],
  );
});
import { backupName, retarget } from "../logic.ts";
test("backup names", () => {
  const at = new Date("2026-12-28T13:05:09Z");
  assert.equal(backupName("notes.txt", at), "notes.backup-20261228-130509.txt");
  assert.equal(backupName(".env", at), ".env.backup-20261228-130509");
  assert.equal(backupName("a.tar.gz", at), "a.tar.backup-20261228-130509.gz");
  assert.equal(
    join("docs", backupName("README", at)),
    "docs/README.backup-20261228-130509",
  );
});
test("references follow renames", () => {
  const ref = (id, path) => ({
    id,
    path,
    entry: { Name: path.split("/").pop() },
  });
  const refs = [
    ref("s", "a/b"),
    ref("s", "a/b/c.txt"),
    ref("s", "a/bc"),
    ref("o", "a/b"),
  ];
  assert.deepEqual(
    retarget(refs, "s", "a/b", "a/z").map(
      (r) => r.id + ":" + r.path + ":" + r.entry.Name,
    ),
    ["s:a/z:z", "s:a/z/c.txt:c.txt", "s:a/bc:bc", "o:a/b:b"],
  );
  assert.deepEqual(
    retarget(refs, "s", "a/b", null).map((r) => r.id + ":" + r.path),
    ["s:a/bc", "o:a/b"],
  );
});
