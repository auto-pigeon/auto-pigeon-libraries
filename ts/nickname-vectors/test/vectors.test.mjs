import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

import { CANONICAL, compareCopies } from "../scripts/check-copies.mjs";

const raw = readFileSync(CANONICAL);
const vectors = JSON.parse(raw.toString("utf8"));
const CHECKER = fileURLToPath(new URL("../scripts/check-copies.mjs", import.meta.url));

// What a verdict word means is each consumer's own mapping (a client's `nicknameIssue` words, AUB's
// refusal sentences); this is the closed vocabulary the file may use.
const CLIENT = new Set(["ok", "empty", "whitespace", "tooShort", "tooLong", "control", "direction"]);
const SERVER = new Set(["ok", "required", "whitespace", "tooShort", "tooLong", "control", "direction", "utf8", "unassigned"]);

test("the file is the documented shape", () => {
  assert.equal(vectors.schema, "nickname-vectors/1");
  assert.ok(Array.isArray(vectors.about) && vectors.about.length > 0);
  assert.ok(vectors.names.length >= 30 && vectors.keys.length >= 10);
  assert.ok(raw.at(-1) === 0x0a, "ends with a newline");
});

test("every id is unique and well formed", () => {
  const ids = [...vectors.names, ...vectors.keys].map((row) => row.id);
  assert.equal(new Set(ids).size, ids.length);
  for (const row of vectors.names) assert.match(row.id, /^NV-\d\d$/);
  for (const row of vectors.keys) assert.match(row.id, /^NK-\d\d$/);
});

test("name rows use the closed vocabularies and say what they send", () => {
  for (const row of vectors.names) {
    assert.equal(typeof row.input, "string", row.id);
    assert.equal(typeof row.why, "string", row.id);
    assert.ok(CLIENT.has(row.client), `${row.id} client ${row.client}`);
    assert.ok(SERVER.has(row.server), `${row.id} server ${row.server}`);
    if (row.repeat !== undefined) assert.ok(Number.isInteger(row.repeat) && row.repeat > 1, row.id);
    if (row.sent !== undefined) assert.equal(typeof row.sent, "string", row.id);
    if (row.serverSent !== undefined) {
      assert.ok(SERVER.has(row.serverSent), `${row.id} serverSent`);
      assert.notEqual(row.serverSent, row.server, `${row.id}: serverSent only where it differs`);
    }
  }
});

test("key rows say whether two names are the same name", () => {
  for (const row of vectors.keys) {
    assert.equal(typeof row.a, "string", row.id);
    assert.equal(typeof row.b, "string", row.id);
    assert.equal(typeof row.same, "boolean", row.id);
  }
});

test("the rows where a client and the server disagree are the recorded set", () => {
  // Wherever these change, the README's table and the owner's decision change with them
  // (AULIBS #3, Andrea 2026-12-09: no outcome that changes what existing users can enter moves
  // without being asked).
  const word = { empty: "required" };
  const disagree = vectors.names
    .filter((row) => (word[row.client] ?? row.client) !== row.server)
    .map((row) => row.id);
  assert.deepEqual(disagree, ["NV-27", "NV-28", "NV-29", "NV-30", "NV-31", "NV-33", "NV-34", "NV-35"]);
});

test("compareCopies: identical, one byte different, and missing", () => {
  const dir = mkdtempSync(join(tmpdir(), "nickname-vectors-"));
  const same = join(dir, "same.json");
  const changed = join(dir, "changed.json");
  writeFileSync(same, raw);
  writeFileSync(changed, Buffer.concat([raw, Buffer.from(" ")]));

  assert.equal(compareCopies([same]).identical, true);
  const report = compareCopies([same, changed, join(dir, "absent.json")]);
  assert.equal(report.identical, false);
  assert.deepEqual(report.results.map((r) => r.status), ["ok", "DIFFERS", "MISSING"]);
  assert.equal(compareCopies([]).identical, false, "no copies is not a pass");
});

test("the command exits 0, 1 and 2 for identical, different and no arguments", () => {
  const dir = mkdtempSync(join(tmpdir(), "nickname-vectors-"));
  const same = join(dir, "same.json");
  const changed = join(dir, "changed.json");
  writeFileSync(same, raw);
  writeFileSync(changed, "{}\n");

  assert.match(execFileSync("node", [CHECKER, same], { encoding: "utf8" }), /^canonical [0-9a-f]{64}\nok /);
  const different = spawnSync("node", [CHECKER, same, changed], { encoding: "utf8" });
  assert.equal(different.status, 1);
  assert.match(different.stdout, /DIFFERS/);
  assert.equal(spawnSync("node", [CHECKER], { encoding: "utf8" }).status, 2);
});
