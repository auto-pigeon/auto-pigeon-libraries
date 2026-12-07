/**
 * What the TypeScript inspector does with a missing or wrong identity record — AULIBS #18, NEW_1010.
 *
 * `@auto-pigeon/apmap-schema`'s `test-vectors/identity-divergence/index.json` states, per vector, what
 * the Go validator does AND what this inspector does. `go/mapio/apmap/identity_divergence_test.go`
 * holds the Go half to it; this file holds the TypeScript half. Both read the SAME index, so neither
 * side can move without a test naming it.
 *
 * The pinned shape is a deliberate, temporary one, not an endorsement. SEMANTICS.md §11 binds SEM-8 and
 * SEM-10 to every object; this inspector reports SEM-8 as a warning, for an entity only, and never
 * reports SEM-10. Raising it would make the write gate (`apmapContractViolations`) refuse every map saved
 * before AUP 120G, which is AUP #22's decision, so these tests fail when someone changes it by accident
 * AND when someone changes it on purpose without updating the index and SEMANTICS.md §11a.
 *
 * Everything below runs the real validator on real documents. Nothing is mocked and no expected JSON is
 * typed here: expectations come from the shared index.
 */
import { describe, expect, it } from 'vitest';
import { analyseApmapIdentity, apmapContractViolations, inspectApmapText, parseApmapText, repairApmapIdentity } from '../src/index.ts';
import { CURRENT_SCHEMA, READABLE_SCHEMAS, vector } from './support/contract.ts';

type TsExpectation = {
  sem_issues: { rule: string; severity: string; path: string }[];
  contract_violations: number;
  identity_analysis: { status: string; sem8: number; sem10: number };
};
type Entry = { file: string; rule: string | null; subject: string; relation: string; why: string; ts: TsExpectation };
type Index = { positive: Entry & { file: string }; vectors: Entry[] };

const INDEX = JSON.parse(vector('test-vectors/identity-divergence/index.json')) as Index;
/** `../valid/x.apmap` (the positive control) lives beside the directory, every other vector inside it. */
const read = (file: string): string => vector(file.startsWith('../') ? `test-vectors/${file.slice(3)}` : `test-vectors/identity-divergence/${file}`);
const inspect = (text: string) => inspectApmapText(text, { schema: CURRENT_SCHEMA, schemas: READABLE_SCHEMAS });

/** The SEM-rule issues only: the Quake-domain advice (`no info_player_start`, …) is not what is being pinned. */
const semIssues = (text: string) =>
  inspect(text).issues
    .filter((issue) => /^SEM-\d+/.test(issue.message))
    .map((issue) => ({ rule: /^(SEM-\d+)/.exec(issue.message)![1], severity: issue.severity, path: issue.path }));

const everything: [string, Entry][] = [['positive control', INDEX.positive], ...INDEX.vectors.map((entry): [string, Entry] => [entry.file, entry])];

describe('the TypeScript inspector against the shared identity-divergence index', () => {
  it.each(everything)('%s: the schema stage has nothing to say, so only the semantic rules can differ', (_name, entry) => {
    expect(inspect(read(entry.file)).issues.filter((issue) => issue.stage === 'schema')).toEqual([]);
  });

  it.each(everything)('%s: reports exactly the SEM issues the index records, with the recorded severity and scope', (_name, entry) => {
    expect(semIssues(read(entry.file))).toEqual(entry.ts.sem_issues);
  });

  it.each(everything)('%s: the write gate admits or refuses it exactly as recorded', (_name, entry) => {
    expect(apmapContractViolations(inspect(read(entry.file)))).toHaveLength(entry.ts.contract_violations);
  });

  it.each(everything)('%s: identity analysis (the editor\'s own check) reports what the index records', (_name, entry) => {
    const analysis = analyseApmapIdentity(parseApmapText(read(entry.file)));
    expect({ status: analysis.status, sem8: analysis.counts.sem8, sem10: analysis.counts.sem10 }).toEqual(entry.ts.identity_analysis);
  });
});

describe('the divergence, stated as a property of the whole set', () => {
  it('SEM-8 is a WARNING and never a contract violation, whatever the object kind (the pinned, deliberate difference)', () => {
    for (const entry of INDEX.vectors) {
      for (const issue of entry.ts.sem_issues) expect(issue.severity, entry.file).toBe('warning');
      expect(entry.ts.contract_violations, entry.file).toBe(0);
    }
  });

  it('only an entity is ever reported: no brush, face or patch SEM-8, and no SEM-10 anywhere', () => {
    for (const entry of INDEX.vectors)
      for (const issue of semIssues(read(entry.file))) {
        expect(issue.rule, entry.file).toBe('SEM-8');
        expect(issue.path, entry.file).toMatch(/^\/entities\/\d+$/);
      }
  });

  it('the diverging vectors really do carry a violation the other validator names (the shared claim is not vacuous)', () => {
    const diverging = INDEX.vectors.filter((entry) => entry.relation !== 'agree-clean');
    expect(diverging.length).toBeGreaterThanOrEqual(5);
    for (const entry of diverging) expect(entry.rule, entry.file).not.toBeNull();
    // The brush case named by the issue is among them, with Go refusing and this inspector silent.
    const brush = INDEX.vectors.find((entry) => entry.file === 'brush-missing-derived-from.apmap')!;
    expect(brush.relation).toBe('go-refuses-ts-silent');
    expect(semIssues(read(brush.file))).toEqual([]);
  });

  it('the negative control: under id_policy minted a missing derived_from is no fault for anyone', () => {
    const control = INDEX.vectors.find((entry) => entry.relation === 'agree-clean')!;
    expect(semIssues(read(control.file))).toEqual([]);
    expect(analyseApmapIdentity(parseApmapText(read(control.file))).status).toBe('clean');
  });
});

describe('read-only diagnostics repair nothing and move no id', () => {
  it.each(INDEX.vectors.map((entry) => [entry.file]))('%s: inspect and analyse leave the decoded document byte-for-byte unchanged', (file) => {
    const text = read(file);
    const document = parseApmapText(text);
    const before = JSON.stringify(document);
    inspect(text);
    analyseApmapIdentity(document);
    expect(JSON.stringify(document)).toBe(before);
    // And the text on disk still decodes to the same thing: nothing was written back.
    expect(JSON.stringify(parseApmapText(text))).toBe(before);
  });

  it('a repair is a separate, explicit call: it returns a NEW document and the input stays as it was', () => {
    const document = parseApmapText(read('brush-missing-derived-from.apmap'));
    const before = JSON.stringify(document);
    const outcome = repairApmapIdentity(document);
    expect(JSON.stringify(document)).toBe(before);
    expect(outcome.outcome).toBe('repaired');
  });

  it('a valid derived document round-trips its identifiers: every id survives decoding unchanged', () => {
    const text = read('../valid/q3-patch-derived-ids.apmap');
    const ids = (source: string): string[] => [...source.matchAll(/"(?:entity_id|brush_id|face_id|patch_id)":\s*"([^"]+)"/g)].map((match) => match[1]);
    expect(ids(JSON.stringify(parseApmapText(text), null, 2)).sort()).toEqual(ids(text).sort());
  });
});
