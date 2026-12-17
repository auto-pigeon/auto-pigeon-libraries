/**
 * The identity-divergence vectors are honest fixtures — AULIBS #18, NEW_1010.
 *
 * `test-vectors/identity-divergence/` pins where the Go validator and the TypeScript inspector
 * disagree about SEM-8 and SEM-10 (its `index.json` says how and why). The two validator suites read
 * that index and assert what each side does. THIS file proves the other half, which no validator
 * test can prove about itself: that a difference between the validators is about the declared
 * mutation and about nothing else.
 *
 * A vector the schema refuses, or one that differs from the base in a second way, is an inadequate
 * fixture — a red against it would be a fixture fault and not a product finding. So each vector is
 * rebuilt here from the base by replaying its declared mutation, and must equal what is on disk.
 */
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { PACKAGE_ROOT, compile, currentVersion, describeErrors, loadCurrentSchema, readJson, vectorIndex } from './helpers.mjs';

const DIR = path.join(PACKAGE_ROOT, 'test-vectors', 'identity-divergence');
const index = readJson(path.join(DIR, 'index.json'));
const at = (relative) => readJson(path.join(DIR, relative));
const base = readJson(path.join(PACKAGE_ROOT, 'test-vectors', index.base));
const validate = compile(loadCurrentSchema());

const entityOf = (document) => document.entities[0];
const brushOf = (document) => entityOf(document).content.find((item) => item.kind === 'brush');
const patchOf = (document) => entityOf(document).content.find((item) => item.kind === 'patch');

/** Replay one declared mutation on a deep copy of the base. The vocabulary is the index's `mutation` object. */
function replay(mutation, name) {
  const document = structuredClone(base);
  document.document_id = at(name).document_id;
  const drop = (object) => { assert.ok('derived_from' in object, `${name}: the base has no derived_from to remove`); delete object.derived_from; };
  const targets = mutation.remove_derived_from === undefined ? [] : [].concat(mutation.remove_derived_from);
  for (const target of targets) {
    const [kind, position] = target.split(':');
    if (kind === 'entity') drop(entityOf(document));
    else if (kind === 'brush') drop(brushOf(document));
    else if (kind === 'patch') drop(patchOf(document));
    else if (kind === 'face') drop(brushOf(document).faces[position === undefined ? mutation.face_index : Number(position)]);
    else assert.fail(`${name}: unknown mutation target ${target}`);
  }
  if (mutation.set_brush_id !== undefined) brushOf(document).brush_id = mutation.set_brush_id;
  if (mutation.set_patch_id !== undefined) patchOf(document).patch_id = mutation.set_patch_id;
  if (mutation.set_id_policy !== undefined) document.id_policy = mutation.set_id_policy;
  return document;
}

test('the index describes this directory exactly: every vector listed, every listing present', () => {
  assert.equal(index.apmap_version, currentVersion());
  const onDisk = fs.readdirSync(DIR).filter((name) => name.endsWith('.apmap')).sort();
  assert.deepEqual(index.vectors.map((entry) => entry.file).sort(), onDisk);
  assert.ok(fs.existsSync(path.join(DIR, index.positive.file)), 'the positive control is a real file');
  for (const entry of index.vectors) {
    for (const member of ['mutation', 'rule', 'subject', 'relation', 'why', 'go', 'ts'])
      assert.ok(member in entry, `${entry.file} lacks ${member}`);
    assert.ok(entry.why.length > 40, `${entry.file}: the rationale is the point of the entry`);
  }
});

test('the base is an unmutated, fully-derived document: all four object kinds carry a record', () => {
  assert.equal(base.id_policy, 'derived');
  assert.ok('derived_from' in entityOf(base));
  assert.ok('derived_from' in brushOf(base));
  assert.ok(brushOf(base).faces.length >= 6 && brushOf(base).faces.every((face) => 'derived_from' in face));
  assert.ok('derived_from' in patchOf(base));
});

test('every vector passes the CURRENT schema, so the schema is not what refuses it', () => {
  for (const entry of index.vectors) {
    const document = at(entry.file);
    assert.equal(document.apmap_version, currentVersion(), entry.file);
    assert.ok(validate(document), `${entry.file} is refused by the schema:\n  ${describeErrors(validate.errors)}`);
  }
  assert.ok(validate(at(index.positive.file)));
});

test('every vector is the base plus its one declared mutation, and nothing else', () => {
  for (const entry of index.vectors)
    assert.deepEqual(at(entry.file), replay(entry.mutation, entry.file), `${entry.file} differs from base + ${JSON.stringify(entry.mutation)}`);
});

test('each declared mutation takes something away, so no vector equals the base', () => {
  for (const entry of index.vectors) {
    const { document_id: _a, ...vector } = at(entry.file);
    const { document_id: _b, ...unmutated } = base;
    assert.notDeepEqual(vector, unmutated, `${entry.file} is the base; it demonstrates nothing`);
  }
});

test('the divergence set never overlaps semantic_invalid, whose claim is that EVERY validator refuses its members', () => {
  const claimed = new Set(vectorIndex().semantic_invalid.map((entry) => entry.file));
  for (const entry of index.vectors) assert.ok(!claimed.has(entry.file), `${entry.file} is in both sets`);
  assert.ok(index.vectors.some((entry) => entry.relation === 'go-refuses-ts-silent'));
});

test('the rule and the Go prediction agree with each other inside the index', () => {
  for (const entry of index.vectors) {
    if (entry.rule === null) { assert.equal(entry.go.problems, 0, entry.file); continue; }
    assert.ok(entry.go.problems >= 1, `${entry.file}: a rule is named but Go is not predicted to refuse`);
    assert.equal(entry.go.identity_problems, entry.go.problems, `${entry.file}: SEM-8 and SEM-10 are the identity subset`);
    assert.ok(entry.go.first_problem_prefix.startsWith(entry.rule), entry.file);
  }
});
