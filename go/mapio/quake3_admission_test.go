package mapio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"testing"

	"github.com/auto-pigeon/auto-pigeon-libraries/go/mapio/apmap"
	"github.com/auto-pigeon/auto-pigeon-libraries/go/mapio/quake3map"
)

// The Quake III admission differential (AULIBS #2), the Go half of
// ts/mapio/test/quake3Admission.test.ts: the same fixtures and the same expected.json.

type quake3Admission struct {
	MixedBrushExport string `json:"mixed_brush_export"`
	Rows             map[string]struct {
		Faces          int      `json:"faces"`
		ParseErrors    int      `json:"parse_errors"`
		Import         string   `json:"import"`
		Rejected       []string `json:"rejected"`
		Validate       []string `json:"validate"`
		Export         string   `json:"export"`
		DocumentSHA256 string   `json:"document_sha256"`
	} `json:"rows"`
}

var semanticRule = regexp.MustCompile(`SEM-[A-Z0-9-]*[0-9]`)

func loadQuake3Admission(t *testing.T) (string, quake3Admission) {
	t.Helper()
	dir := filepath.Join(quake3FixtureDir(t), "quake3-admission")
	data, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected quake3Admission
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected.Rows) == 0 {
		t.Fatal("expected.json names no row")
	}
	return dir, expected
}

// admissionConvert runs one direction; validate is the caller's explicit choice, never a default.
func admissionConvert(t *testing.T, direction, name string, data []byte, validate bool) ([]byte, error) {
	t.Helper()
	resolved, ok := LookupDirection(direction)
	if !ok {
		t.Fatalf("no %s direction", direction)
	}
	output, _, err := Convert(context.Background(), resolved, name, data, Options{Validate: validate})
	return output, err
}

func admissionExportCode(t *testing.T, document []byte) string {
	t.Helper()
	_, err := admissionConvert(t, "apmap-to-q3map", "admission.apmap", document, false)
	if err == nil {
		return ""
	}
	var refused *apmap.Quake3MapError
	if !errors.As(err, &refused) {
		t.Fatalf("export failed without a Quake III code: %v", err)
	}
	return refused.Code
}

func TestQuake3AdmissionDifferential(t *testing.T) {
	dir, expected := loadQuake3Admission(t)
	for file, row := range expected.Rows {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Base(file)
			parsed, err := quake3map.Parse(context.Background(), quake3map.DecodeText(data))
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed.Errors) != row.ParseErrors {
				t.Fatalf("parse errors = %d (%v), want %d", len(parsed.Errors), parsed.Errors, row.ParseErrors)
			}
			if row.Faces != 0 && parsed.Stats.Faces != row.Faces {
				t.Fatalf("faces = %d, want %d", parsed.Stats.Faces, row.Faces)
			}

			document, err := admissionConvert(t, "q3map-to-apmap", name, data, false)
			if row.Import != "" {
				var refused *apmap.Quake3ImportError
				if !errors.As(err, &refused) || refused.Code != row.Import || len(document) != 0 {
					t.Fatalf("import = %d bytes, %v; want refusal %s", len(document), err, row.Import)
				}
				codes := []string{}
				for _, brush := range refused.Rejected {
					codes = append(codes, brush.Codes...)
				}
				if !reflect.DeepEqual(codes, row.Rejected) {
					t.Fatalf("rejected codes = %v, want %v", codes, row.Rejected)
				}
				// Asking for validation cannot soften a refusal: the same typed error comes first.
				if _, err := admissionConvert(t, "q3map-to-apmap", name, data, true); !errors.As(err, &refused) || refused.Code != row.Import {
					t.Fatalf("import with validation = %v; want refusal %s", err, row.Import)
				}
				return
			}
			if err != nil {
				t.Fatalf("tolerant import refused: %v", err)
			}

			rules := []string{}
			if _, err := admissionConvert(t, "q3map-to-apmap", name, data, true); err != nil {
				var invalid *ValidationError
				if !errors.As(err, &invalid) || len(invalid.SchemaProblems) != 0 {
					t.Fatalf("explicit validation failed another way: %v", err)
				}
				seen := map[string]bool{}
				for _, problem := range invalid.SemanticProblems {
					rule := semanticRule.FindString(problem)
					if rule == "" {
						rule = problem
					}
					if !seen[rule] {
						seen[rule] = true
						rules = append(rules, rule)
					}
				}
				sort.Strings(rules)
			}
			if !reflect.DeepEqual(rules, row.Validate) {
				t.Errorf("explicit validation cites %v, want %v", rules, row.Validate)
			}
			if got := admissionExportCode(t, document); got != row.Export {
				t.Errorf("export code = %q, want %q", got, row.Export)
			}
			if row.DocumentSHA256 != "" || row.Export == "" {
				digest := sha256.Sum256([]byte(withoutProducer(t, string(document), true)))
				if got := hex.EncodeToString(digest[:]); got != row.DocumentSHA256 {
					t.Errorf("document_sha256 = %s, want %s", got, row.DocumentSHA256)
				}
			}
		})
	}
}

// A brush that mixes syntaxes inside itself cannot be imported (the parser refuses it), so the
// export refusal is reached by editing a document, as the TypeScript half does.
func TestQuake3AdmissionMixedBrushExportCode(t *testing.T) {
	dir, expected := loadQuake3Admission(t)
	data, err := os.ReadFile(filepath.Join(dir, "ordinary.map"))
	if err != nil {
		t.Fatal(err)
	}
	imported, err := admissionConvert(t, "q3map-to-apmap", "ordinary.map", data, false)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(imported, &document); err != nil {
		t.Fatal(err)
	}
	var face map[string]any
	for _, raw := range document["entities"].([]any)[0].(map[string]any)["content"].([]any) {
		if item := raw.(map[string]any); item["kind"] == "brush" {
			face = item["faces"].([]any)[0].(map[string]any)
			break
		}
	}
	face["projection"] = map[string]any{"mode": "brush_primitives",
		"matrix": []any{[]any{0.0078125, 0, 0}, []any{0, 0.0078125, 0}}}
	delete(face, "tail")
	edited, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if got := admissionExportCode(t, edited); got != expected.MixedBrushExport {
		t.Fatalf("export code = %q, want %q", got, expected.MixedBrushExport)
	}
}
