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
