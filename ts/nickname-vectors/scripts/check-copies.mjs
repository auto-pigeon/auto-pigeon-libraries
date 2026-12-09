#!/usr/bin/env node
// Is every given copy of nickname-vectors.json byte-identical to the canonical file?
//
//   node scripts/check-copies.mjs <path> [<path> ...]
//
// Prints one line per copy (`ok`, `DIFFERS` or `MISSING`, then the path and the SHA-256) and exits
// 0 only when every copy is identical, 1 when any is not, 2 on a usage error. It reads files and
// writes nothing. A consumer's own suite calls `compareCopies` (or runs this file) against the
// AULIBS checkout; AULIBS does not know where any consumer keeps its copy.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

export const CANONICAL = fileURLToPath(new URL("../nickname-vectors.json", import.meta.url));

const sha256 = (bytes) => createHash("sha256").update(bytes).digest("hex");

/**
 * @param {string[]} copies paths to compare with the canonical file
 * @param {string} [canonical] the canonical file; this package's own by default
 * @returns {{ canonical: { path: string, sha256: string }, results: { path: string, status: "ok"|"DIFFERS"|"MISSING", sha256?: string }[], identical: boolean }}
 */
export function compareCopies(copies, canonical = CANONICAL) {
  const want = sha256(readFileSync(canonical));
  const results = copies.map((path) => {
    let bytes;
    try {
      bytes = readFileSync(path);
    } catch {
      return { path, status: "MISSING" };
    }
    const digest = sha256(bytes);

    return { path, status: digest === want ? "ok" : "DIFFERS", sha256: digest };
  });

  return {
    canonical: { path: canonical, sha256: want },
    results,
    identical: results.length > 0 && results.every((r) => r.status === "ok"),
  };
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  const copies = process.argv.slice(2);
  if (copies.length === 0) {
    console.error("usage: check-copies.mjs <path-to-a-copy> [<path-to-a-copy> ...]");
    process.exit(2);
  }
  const report = compareCopies(copies);
  console.log(`canonical ${report.canonical.sha256}`);
  for (const r of report.results) console.log(`${r.status.padEnd(8)} ${r.sha256 ?? "-".repeat(64)} ${r.path}`);
  process.exit(report.identical ? 0 : 1);
}
