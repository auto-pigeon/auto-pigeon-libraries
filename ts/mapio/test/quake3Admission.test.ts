/**
 * The Quake III admission differential, shared with Go (`go/mapio/quake3_admission_test.go`) — AULIBS #2.
 *
 * Four steps per fixture, kept apart: parse, import, explicit validation, export. The importer never
 * validates, so a document can be admitted that `inspectApmapText` then refuses; the rows pin exactly
 * which, in both languages, so that a change of admission is a visible decision rather than a drift.
 */
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  MapExportError, Quake3ImportError, apmapContractViolations, apmapFromQuake3Map, canonicalApmapText, inspectApmapText,
  mapTextFromApmap, parseApmapText, parseQuake3Map, sha256Hex,
} from '../src/index.ts';
import { CURRENT_SCHEMA, READABLE_SCHEMAS } from './support/contract.ts';

const DIR = new URL('./fixtures/quake3-admission/', import.meta.url);

type Row = { faces: number; parse_errors?: number; import: string; rejected: string[]; validate: string[]; export: string; document_sha256: string };
const expected = JSON.parse(readFileSync(new URL('expected.json', DIR), 'utf8')) as { mixed_brush_export: string; rows: Record<string, Row> };

const read = (file: string) => {
  const bytes = new Uint8Array(readFileSync(new URL(file, DIR)));
  const name = file.split('/').pop()!;
  const parsed = parseQuake3Map(new TextDecoder('utf-8').decode(bytes));
  return { parsed, run: () => apmapFromQuake3Map(parsed, { sourceMap: name, sourceSha256: sha256Hex(bytes) }) };
};
const withoutProducer = (text: string): string => text.split('\n').filter((line) => !/^\s*"producer(_version)?":/.test(line)).join('\n');
const exportCode = (text: string): string => {
  try { mapTextFromApmap(parseApmapText(text)); return ''; } catch (error) {
    if (error instanceof MapExportError) return error.code;
    throw error;
  }
};

describe('Quake III admission differential', () => {
  it.each(Object.entries(expected.rows))('%s parses, imports, validates and exports as recorded', (file, row) => {
    const { parsed, run } = read(file);
    expect(parsed.errors.length).toBe(row.parse_errors ?? 0);
    if (row.faces) expect(parsed.stats.faces).toBe(row.faces);

    if (row.import) {
      let refused: unknown;
      try { run(); } catch (error) { refused = error; }
      expect(refused).toBeInstanceOf(Quake3ImportError);
      expect((refused as Quake3ImportError).code).toBe(row.import);
      expect(((refused as Quake3ImportError).detail.rejected ?? []).flatMap((one) => one.codes)).toEqual(row.rejected);
      return;
    }
    const text = canonicalApmapText(run().document);
    const violations = apmapContractViolations(inspectApmapText(text, { schema: CURRENT_SCHEMA, schemas: READABLE_SCHEMAS }));
    expect(violations.filter((issue) => issue.stage === 'schema')).toEqual([]);
    const rules = violations.map((issue) => /SEM-[A-Z0-9-]*[0-9]/.exec(issue.message)?.[0] ?? issue.message);
    expect([...new Set(rules)].sort()).toEqual(row.validate);
    expect(exportCode(text)).toBe(row.export);
    if (row.document_sha256 || !row.export) expect(sha256Hex(new TextEncoder().encode(withoutProducer(text)))).toBe(row.document_sha256);
  });

  it('refuses a brush that mixes syntaxes inside itself, by the shared code', () => {
    const document = JSON.parse(canonicalApmapText(read('ordinary.map').run().document));
    const face = document.entities[0].content.find((item: { kind: string }) => item.kind === 'brush').faces[0];
    face.projection = { mode: 'brush_primitives', matrix: [[0.0078125, 0, 0], [0, 0.0078125, 0]] };
    delete face.tail;
    expect(exportCode(JSON.stringify(document))).toBe(expected.mixed_brush_export);
  });
});
