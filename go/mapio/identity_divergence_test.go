package mapio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/auto-pigeon/auto-pigeon-libraries/go/mapio/apmap"
	"github.com/auto-pigeon/auto-pigeon-libraries/go/mapio/internal/apmaptest"
)

// What the Go validator does with a missing or wrong identity record — AULIBS #18, NEW_1010.
//
// `ts/apmap-schema/test-vectors/identity-divergence/index.json` states, per vector, what this
// validator does and what the TypeScript inspector does. `ts/mapio/test/identityDivergence.test.ts`
// holds the TypeScript half to it; this file holds the Go half. Both read the SAME index, so neither
// side can move without a test naming it.
//
// The Go side is the strict one and is the one AUB and AUE consume: SEM-8 and SEM-10 are refusals
// for EVERY identified object — entity, brush, face and patch — and they are the `IdentityProblems`
// subset, which is what lets a caller tell "your provenance is wrong" from "your geometry is wrong".
// The tests run the real validator on real documents; nothing is mocked and no expected text is typed
// here beyond what the shared index records.

type divergenceExpectation struct {
	Problems           int    `json:"problems"`
	IdentityProblems   int    `json:"identity_problems"`
	FirstProblemPrefix string `json:"first_problem_prefix"`
}

type divergenceEntry struct {
	File     string                `json:"file"`
	Rule     *string               `json:"rule"`
	Subject  string                `json:"subject"`
	Relation string                `json:"relation"`
	Go       divergenceExpectation `json:"go"`
}

type divergenceIndex struct {
	APMapVersion string            `json:"apmap_version"`
	Positive     divergenceEntry   `json:"positive"`
	Vectors      []divergenceEntry `json:"vectors"`
}

func loadDivergenceIndex(t *testing.T) divergenceIndex {
	t.Helper()
	if apmaptest.PackageRoot() == "" {
		t.Skip("the auto-pigeon-libraries contract package is not beside this checkout")
	}
	data, err := os.ReadFile(filepath.Join(apmaptest.Vectors(), "identity-divergence", "index.json"))
	if err != nil {
		t.Fatalf("reading the identity-divergence index: %v", err)
	}
	var index divergenceIndex
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatalf("parsing the identity-divergence index: %v", err)
	}
	if index.APMapVersion != apmap.CurrentVersion() {
		t.Fatalf("the index is for APMap %s and this build writes %s", index.APMapVersion, apmap.CurrentVersion())
	}
	if len(index.Vectors) == 0 {
		t.Fatal("the identity-divergence index has no vectors")
	}
	return index
}

func divergenceBytes(t *testing.T, entry divergenceEntry) []byte {
	t.Helper()
	// The positive control is `../valid/...`; every other vector sits beside the index.
	path := filepath.Join(apmaptest.Vectors(), "identity-divergence", filepath.FromSlash(entry.File))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

func divergenceCases(index divergenceIndex) []divergenceEntry {
	return append([]divergenceEntry{index.Positive}, index.Vectors...)
}

func TestIdentityDivergenceGoRefusesEveryObjectKindAsTheIndexRecords(t *testing.T) {
	index := loadDivergenceIndex(t)
	for _, entry := range divergenceCases(index) {
		t.Run(entry.File, func(t *testing.T) {
			data := divergenceBytes(t, entry)
			document, err := apmap.Decode(string(data), entry.File)
			if err != nil {
				t.Fatalf("decoding: %v", err)
			}

			// The schema must accept it: otherwise a missing semantic check would look conformant
			// because the schema did the refusing.
			schema, err := apmap.SchemaForDocument(document)
			if err != nil {
				t.Fatalf("resolving the contract: %v", err)
			}
			if problems, err := apmap.ValidateAgainstSchemaContext(context.Background(), document, schema); err != nil || len(problems) > 0 {
				t.Fatalf("the schema refused the vector (err=%v): %s", err, strings.Join(problems, "; "))
			}

			problems := apmap.SemanticProblems(document)
			if len(problems) != entry.Go.Problems {
				t.Fatalf("%d semantic problems, index says %d:\n  %s", len(problems), entry.Go.Problems, strings.Join(problems, "\n  "))
			}
			identity := apmap.IdentityProblems(document)
			if len(identity) != entry.Go.IdentityProblems {
				t.Fatalf("%d identity problems, index says %d:\n  %s", len(identity), entry.Go.IdentityProblems, strings.Join(identity, "\n  "))
			}
			if entry.Rule == nil {
				if len(problems) != 0 {
					t.Fatalf("a control with no rule has problems: %v", problems)
				}
				return
			}
			// The same rule on every problem, and the identity subset IS the whole problem list:
			// a provenance fault must never be mistaken for a geometry one.
			for _, problem := range problems {
				if !strings.HasPrefix(problem, *entry.Rule+" ") {
					t.Fatalf("problem %q is not %s", problem, *entry.Rule)
				}
			}
			if strings.Join(identity, "\n") != strings.Join(problems, "\n") {
				t.Fatalf("identity problems %v differ from semantic problems %v", identity, problems)
			}
			if !strings.HasPrefix(problems[0], entry.Go.FirstProblemPrefix) {
				t.Fatalf("first problem %q does not start %q", problems[0], entry.Go.FirstProblemPrefix)
			}
			var semantic *apmap.SemanticError
			if err := apmap.ValidateDocument(document, apmap.ValidateOptions{Source: entry.File}); !errors.As(err, &semantic) {
				t.Fatalf("ValidateDocument = %v, want a *SemanticError", err)
			}
		})
	}
}

// The public entry AUB's validate endpoint and AUE's conversion share: a refusal is a Report, not an
// exception, and its IdentityProblems field is what lets the caller word the refusal as provenance.
func TestIdentityDivergenceThroughTheLibraryEntryPointIsAReportNotAnException(t *testing.T) {
	index := loadDivergenceIndex(t)
	for _, entry := range divergenceCases(index) {
		t.Run(entry.File, func(t *testing.T) {
			report, err := Validate(context.Background(), entry.File, divergenceBytes(t, entry), ValidateOptions{})
			if err != nil {
				t.Fatalf("Validate returned an error for a document that merely fails a rule: %v", err)
			}
			if report.Unreadable != "" {
				t.Fatalf("unreadable: %s", report.Unreadable)
			}
			if len(report.SchemaProblems) != 0 {
				t.Fatalf("schema problems: %v", report.SchemaProblems)
			}
			if got := len(report.SemanticProblems); got != entry.Go.Problems {
				t.Fatalf("%d semantic problems, index says %d: %v", got, entry.Go.Problems, report.SemanticProblems)
			}
			if got := len(report.IdentityProblems); got != entry.Go.IdentityProblems {
				t.Fatalf("%d identity problems, index says %d: %v", got, entry.Go.IdentityProblems, report.IdentityProblems)
			}
			if wantValid := entry.Go.Problems == 0; report.Valid != wantValid {
				t.Fatalf("Valid = %v, want %v", report.Valid, wantValid)
			}
		})
	}
}

// The strictness is about SEM-8 under `id_policy: derived` and nowhere else: the same missing record
// under `minted` is no fault, in this validator or the other.
func TestIdentityDivergenceMintedPolicyNeverNeedsADerivation(t *testing.T) {
	index := loadDivergenceIndex(t)
	seen := false
	for _, entry := range index.Vectors {
		if entry.Relation != "agree-clean" {
			continue
		}
		seen = true
		document, err := apmap.Decode(string(divergenceBytes(t, entry)), entry.File)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := document.Get("id_policy"); got != "minted" {
			t.Fatalf("%s: id_policy = %v, want minted", entry.File, got)
		}
		if problems := apmap.IdentityProblems(document); len(problems) != 0 {
			t.Fatalf("%s: %v", entry.File, problems)
		}
	}
	if !seen {
		t.Fatal("the index has no agree-clean control")
	}
}

// Validation is a call that reads: it never repairs a record, never mints an id and never rewrites
// the document it was handed.
func TestIdentityDivergenceValidationIsReadOnly(t *testing.T) {
	index := loadDivergenceIndex(t)
	for _, entry := range index.Vectors {
		t.Run(entry.File, func(t *testing.T) {
			document, err := apmap.Decode(string(divergenceBytes(t, entry)), entry.File)
			if err != nil {
				t.Fatal(err)
			}
			before, err := apmap.Encode(document)
			if err != nil {
				t.Fatal(err)
			}
			_ = apmap.SemanticProblems(document)
			_ = apmap.IdentityProblems(document)
			_ = apmap.ValidateDocument(document, apmap.ValidateOptions{Source: entry.File})
			after, err := apmap.Encode(document)
			if err != nil {
				t.Fatal(err)
			}
			if before != after {
				t.Fatal("validating the document changed it")
			}
		})
	}
}
