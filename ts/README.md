# TypeScript packages

One folder per package.

| package | what it is |
| --- | --- |
| [`apmap-schema/`](apmap-schema/) | the canonical APMap JSON Schema (1.5 current; 1.0–1.4 frozen, readable) and its conformance vectors. Schema and tests only, no runtime code. |
| [`health-contract/`](health-contract/) | the cross-stack `/version` and `/healthz` schemas, and the topology-independent Gatus base configuration. Schemas and one static template, no runtime code. |
| [`nickname-vectors/`](nickname-vectors/) | the canonical vectors for the nickname rule and the byte-identity check for every consumer's copy. Data and a checker, no nickname implementation. |
| [`incident-contract/`](incident-contract/) | the cross-stack incident envelope, the canonical incident-code taxonomy, the correlation-id convention and the central redaction rules. Contract data plus a dependency-free reference implementation; no transport and no SDK. |
| [`lighting-rules/`](lighting-rules/) | the lighting rule-inference contract: the game-independent analysis and held-out validation artifacts, and the shape of the per-game lighting vocabulary they are read through. Schemas only, no runtime code. |
| [`offline-workspace-contract/`](offline-workspace-contract/) | the cross-stack contract for Offline Shared Workspaces: the entity schemas, the Offline role → capability table, the stable refusal codes, the state machines with their guards and idempotency identities, and the product's fixed durations. Contract data plus a dependency-free reference implementation; no persistence, no endpoints, no UI. |
| [`mapio/`](mapio/) | the TypeScript map/APMap IO core: Quake 1/II/III `.map` readers and writers, APMap decode, canonical text, identity and on-demand validation. TypeScript source plus a `tsc` build to `dist/` on pack; one runtime dependency, `ajv`. |

The APMap reader/writer/validator library is `mapio/`, and it consumes `apmap-schema` rather than
embedding a copy of it.

Each package folder contains, at minimum:

```text
ts/<package-name>/
├── README.md       # what it is, how to use it, its public surface
├── used-by.json    # consumers, validating against ../../meta/used-by.schema.json
├── package.json    # with a `test` script — ./run.sh test calls it
└── src/ …  tests …
```

Rules that apply to every package here:

- **A package with no tests is not accepted.** `./run.sh test` runs each
  package's own `test` script from its own directory, so the package chooses its
  runner.
- **`used-by.json` is not optional**, and neither half of its protocol is. Read
  it and check the listed consumers before changing anything; a consumer repo
  adopting the package adds itself to it. See `AGENTS.md` §3.
- **Validation is on-demand only.** No checking on import, on construction, on
  load, on save, or on a timer. See `AGENTS.md` §2.1.
- Package names are lowercase kebab-case, matching the folder name, and the
  folder name is what `used-by.json`'s `package` field records (`ts/<name>`).

Consumers depend on a package by local path during development; see `AGENTS.md`
§5, including the unsolved Docker-build-context issue that the first adoption in
each consuming repository has to decide on.
