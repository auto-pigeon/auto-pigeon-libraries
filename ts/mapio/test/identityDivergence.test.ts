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
  identity_analysis: {
    status: string; sem8: number; sem10: number;
    /** Required exactly when the status is `unsupported`: the refusal names its object, rule and reason. */
    rejections?: { kind: string; where: string; rule: string; reason: string }[];
  };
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
    const { rejections, ...counts } = entry.ts.identity_analysis;
    expect({ status: analysis.status, sem8: analysis.counts.sem8, sem10: analysis.counts.sem10 }).toEqual(counts);
    // An `unsupported` verdict is a finding, so it names what it found: the object, the rule the Go validator
    // names for it and why no repair is offered. A `clean` or `repairable` one has no rejections to pin.
    expect(analysis.rejections.map(({ kind, where, rule, reason }) => ({ kind, where, rule, reason }))).toEqual(rejections ?? []);
    expect(analysis.rejected).toBe((rejections ?? []).length);
  });

  it.each(everything)('%s: the rule identity analysis names is the rule the Go validator names, at the address Go names', (_name, entry) => {
    const analysis = analyseApmapIdentity(parseApmapText(read(entry.file)));
    const [finding] = analysis.rejections;
    if (!finding) return;
    // `entry.rule` is `SEM-8`/`SEM-10`; the analysis says `sem8`/`sem10`. The index pins the first problem,
    // and every vector that rejects has one object whose rule is that one.
    expect(`SEM-${finding.rule.slice(3)}`).toBe(entry.rule);
  });
});

describe('a patch is an identified object like any other (SEMANTICS.md §11, AULIBS #19)', () => {
  const withoutPatchRecord = (document: ReturnType<typeof parseApmapText>) => {
    const copy = structuredClone(document);
    for (const item of copy.entities[0].content) if (item.kind === 'patch') delete item.derived_from;
    return copy;
  };

  it('a patch with no derived_from is not clean: it is a SEM-8 finding at the address Go names, and nothing is offered', () => {
    const document = parseApmapText(read('patch-missing-derived-from.apmap'));
    const analysis = analyseApmapIdentity(document);
    expect(analysis.status).toBe('unsupported');
    expect(analysis.rejections).toEqual([{ kind: 'patch', id: expect.stringMatching(/^pat_[0-9a-f]{16}$/), where: 'entities[0].content[2]', rule: 'sem8', reason: 'patch_identity' }]);
    expect(analysis.operationId).toBe('');
    expect(repairApmapIdentity(document)).toEqual({ outcome: 'unsupported', analysis });
  });

  it('a patch id that is not its derivation is a SEM-10 finding', () => {
    const analysis = analyseApmapIdentity(parseApmapText(read('patch-id-is-not-its-derivation.apmap')));
    expect(analysis.status).toBe('unsupported');
    expect(analysis.rejections.map((r) => [r.kind, r.rule, r.where])).toEqual([['patch', 'sem10', 'entities[0].content[2]']]);
  });

  it('a correctly derived patch is clean, and the document is examined for it (the base has four object kinds)', () => {
    const analysis = analyseApmapIdentity(parseApmapText(read('../valid/q3-patch-derived-ids.apmap')));
    expect(analysis.status).toBe('clean');
    expect(analysis.rejected).toBe(0);
    // entity + brush + 6 faces + patch: the patch is walked, not skipped.
    const brushFaces = 6;
    expect(analysis.examined).toBe(1 + 1 + brushFaces + 1);
  });

  it('a patch whose record mandates nothing (an operation record) is not a violation, as in Go', () => {
    const document = parseApmapText(read('../valid/q3-patch-derived-ids.apmap'));
    const patch = document.entities[0].content.find((item) => item.kind === 'patch')!;
    (patch as { derived_from?: unknown }).derived_from = { kind: 'operation', operation_id: 'op', operation: 'x', ordinal: 0 };
    expect(analyseApmapIdentity(document).status).toBe('clean');
  });

  it('under id_policy minted a patch needs no record', () => {
    const document = parseApmapText(read('minted-brush-without-derived-from.apmap'));
    const copy = withoutPatchRecord(document);
    expect(analyseApmapIdentity(copy).status).toBe('clean');
  });

  it('a patch finding refuses the WHOLE document, so a repairable brush beside it is not half-repaired', () => {
    const document = withoutPatchRecord(parseApmapText(read('brush-missing-derived-from.apmap')));
    expect(analyseApmapIdentity(parseApmapText(read('brush-missing-derived-from.apmap'))).status).toBe('repairable');
    const analysis = analyseApmapIdentity(document);
    expect(analysis.status).toBe('unsupported');
    expect(analysis.counts.total).toBe(0);
    expect(repairApmapIdentity(document).outcome).toBe('unsupported');
  });

  it('geometry-valid, unrelated objects are not findings: a brush-and-entity-only document never rejects a patch', () => {
    for (const file of ['brush-missing-derived-from.apmap', 'face-missing-derived-from.apmap', 'brush-id-is-not-its-derivation.apmap'])
      expect(analyseApmapIdentity(parseApmapText(read(file))).rejections.filter((r) => r.kind === 'patch'), file).toEqual([]);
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
