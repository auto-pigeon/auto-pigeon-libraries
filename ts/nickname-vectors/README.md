# `@auto-pigeon/nickname-vectors`

The one canonical vector file for the Auto-Pigeon **nickname rule**: what a nickname may contain,
and when two nicknames are the same name. **Data and a checker only.** There is no nickname
implementation in this package and none is planned: AULIBS #3 (decided by the owner, 2026-12-09) is
*alternative B* — every product keeps its own validator, and one file of vectors is what keeps them
honest. Account look-alikes (two names that render alike and are different keys) are a separate
decision and live in `auto-pigeon-backend` #103.

```text
nickname-vectors.json        the canonical vectors (schema nickname-vectors/1)
scripts/check-copies.mjs     are these copies byte-identical to the canonical file?
```

## What a consumer does

1. **Keep a byte-identical copy** of `nickname-vectors.json` in its own tree, next to the test that
   reads it. A copy, not a path into this repository: a consumer's build must not need an AULIBS
   checkout to run its tests.
2. **Run every row through its real nickname validator** in its ordinary test suite — the client's
   `nicknameIssue` / `sanitizeNickname`, the server's `ValidateNickname` / `NicknameKey` — never a
   re-implementation inside the test. A red row means that validator's rule moved: change the file
   (here, and every copy in the same change), after the owner has decided the new answer.
3. **Check the copy against the canonical file**, from the consumer's suite or by hand:

   ```bash
   # from ts/nickname-vectors, with the sibling checkouts beside this repository
   node scripts/check-copies.mjs ../../../auto-pigeon-gallery/src/auth/nickname-vectors.json \
                                 ../../../auto-pigeon/frontend/src/test/nickname-vectors.json \
                                 ../../../auto-pigeon-backend/internal/social/testdata/nickname-vectors.json
   # canonical <sha256>
   # ok       <sha256> ../../../auto-pigeon-gallery/src/auth/nickname-vectors.json
   # exit 0 when every copy is identical, 1 when one differs or is missing, 2 with no arguments
   ```

   or, in a test, `import { compareCopies } from "@auto-pigeon/nickname-vectors/check-copies"`.

## The file

`names[]` — one input per row. `client` is the verdict of the TypeScript clients' `nicknameIssue`,
`server` is the verdict of the Go server on the raw input; `sent` is what a client submits when it
is not the input (it trims), and `serverSent` the server's verdict on that when it differs; `repeat`
means the input is that many copies of `input`. `keys[]` — two nicknames and whether they are the
same name. The verdict words are the closed vocabularies `test/vectors.test.mjs` pins. A row where
`client` and `server` disagree is a **recorded difference, not a target**.

## Where TypeScript and Go differ today

Seven rows, from the file (a lone surrogate, NV-32, is carried in the clients' test source because
JSON parsers refuse it; the server's JSON decoder turns it into U+FFFD, which is NV-31).

| Row | Input | TypeScript client | Go server | What a person meets | Alignment moves what users can enter? |
| --- | --- | --- | --- | --- | --- |
| NV-27 | private-use code point at the end | refuses (`control`) | refuses (`unassigned`) | the same refusal, different word | no |
| NV-28 | NEL (U+0085) inside the name | refuses (`control`) | refuses (`whitespace`) | the same refusal, different word | no |
| NV-29 | NEL at the end | refuses (`control`) | **accepts** (trims it as whitespace) | client stricter than the server | **yes** if the client loosens |
| NV-30 | leading byte-order mark | trims it, sends `Grace`, accepts | refuses the raw input, accepts what is sent | none | no |
| NV-31 | U+FFFD replacement character | **accepts** | refuses (`utf8`) | one wasted round trip, then a format error | no if the client tightens; **yes** if the server loosens |
| NV-33 | unassigned code point (U+0378) | **accepts** | refuses (`unassigned`) | as NV-31 | same |
| NV-34 | noncharacter (U+FFFF) | **accepts** | refuses (`unassigned`) | as NV-31 | same |
| NV-35 | emoji added in Unicode 16 | accepts | accepts, **with the pinned toolchain's Unicode 17.0.0 tables**; refuses (`unassigned`) when built with a toolchain whose tables are older | none today; a toolchain change moves it | **yes**, silently, if the toolchain moves backwards |

NV-35 is listed because the *server* column depends on the Go toolchain that built the server: the
Dockerfile pins go1.27.4, whose `unicode` tables are 17.0.0 and which accepts the emoji; an older
toolchain (Unicode 15.0.0, as the server was first measured) refuses it. A server suite that runs
this file should fail loudly, naming `unicode.Version`, when its toolchain differs from the one
the column was recorded with, rather than report a rule change that is a toolchain change.

Each row's resolution is the **owner's decision** before anything changes: tightening a client to
the server's answer moves no accepted name (the server already refuses it); loosening the server, or
loosening a client past the server, changes what existing users can enter.

## Tests

```bash
npm test        # node --test; no dependencies
```

`./run.sh test` at the repository root runs it with every other package.
