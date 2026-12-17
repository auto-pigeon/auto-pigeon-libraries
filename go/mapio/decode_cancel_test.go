package mapio

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/auto-pigeon/auto-pigeon-libraries/go/mapio/apmap"
)

// cancelAtLook is a context that reports Canceled from its n-th Err() on. The decoder looks at its
// context before its first token and then every few hundred tokens, so a small n is a cancel that
// arrives part-way through decoding a document, with no clock to make the test flaky.
type cancelAtLook struct {
	context.Context
	n     int
	looks int
}

func (c *cancelAtLook) Err() error {
	c.looks++
	if c.looks >= c.n {
		return context.Canceled
	}
	return nil
}

// A document big enough that a decode takes thousands of strides, and no valid APMap: the decode
// is what is under test, and it runs before any validation.
func bigJSON(items int) []byte {
	var out strings.Builder
	out.WriteString(`{"apmap_version":"1.2","game":"quake3","blob":[`)
	for i := 0; i < items; i++ {
		if i > 0 {
			out.WriteByte(',')
		}
		fmt.Fprintf(&out, "%d", i)
	}
	out.WriteString(`]}`)
	return []byte(out.String())
}

// NEW_1245: a cancel that arrives while the document is being decoded is honoured there, not after
// the whole tree has been built. apmap-to-q3map keeps its own refusal code; the other directions
// return the context's error, as they did for a cancel before the decode.
func TestConvertFromAPMapStopsDecodingOnACancel(t *testing.T) {
	data := bigJSON(200000)
	for _, name := range []string{"apmap-to-q3map", "apmap-to-q1map"} {
		direction, ok := LookupDirection(name)
		if !ok {
			t.Fatalf("no direction %s", name)
		}
		t.Run(name, func(t *testing.T) {
			ctx := &cancelAtLook{Context: context.Background(), n: 4}
			output, result, err := Convert(ctx, direction, "big.apmap", data, Options{})
			if output != nil || err == nil {
				t.Fatalf("got output=%d bytes, err=%v; want a refusal and no output", len(output), err)
			}
			if result.OutputBytes != 0 {
				t.Errorf("OutputBytes = %d, want 0", result.OutputBytes)
			}
			if direction.To == FormatQ3Map {
				var q3 *apmap.Quake3MapError
				if !errors.As(err, &q3) || q3.Code != apmap.Q3MapCodeCancelled {
					t.Errorf("err = %v (%T), want the q3map_cancelled refusal", err, err)
				}
			} else {
				if !errors.Is(err, context.Canceled) {
					t.Errorf("err = %v, want context.Canceled", err)
				}
				if refusal := RefusalOf(err); refusal.Code != RefusalCancelled {
					t.Errorf("refusal code = %q, want %q", refusal.Code, RefusalCancelled)
				}
			}
			if strings.Contains(err.Error(), "not valid JSON") {
				t.Errorf("a cancel was reported as a JSON verdict: %v", err)
			}
		})
	}
}

// Validate documents its only error as a cancelled context: a cancel during the decode is that,
// not an "unreadable" report on a document that was merely large.
func TestValidateStopsDecodingOnACancel(t *testing.T) {
	ctx := &cancelAtLook{Context: context.Background(), n: 3}
	report, err := Validate(ctx, "big.apmap", bigJSON(200000), ValidateOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if report.Unreadable != "" {
		t.Errorf("Unreadable = %q, want empty: a cancel is not a verdict on the document", report.Unreadable)
	}
}

// The negative control: a document that is not JSON is still reported as such when nothing cancels.
func TestAnUncancelledBadDocumentIsStillAJSONVerdict(t *testing.T) {
	direction, _ := LookupDirection("apmap-to-q3map")
	_, _, err := Convert(context.Background(), direction, "bad.apmap", []byte(`{"a":`), Options{})
	if err == nil || !strings.Contains(err.Error(), "not valid JSON") {
		t.Fatalf("err = %v, want the not-valid-JSON refusal", err)
	}
}
