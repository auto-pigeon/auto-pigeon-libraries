package apmap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// scriptedContext is a context that reports cancelled from its n-th Err() on. It lets a test say
// "the cancel arrives at the fourth look" without a clock, and counts the looks, which is how a test
// proves the decoder stopped looking (and so reading) the moment it was cancelled.
type scriptedContext struct {
	context.Context
	cancelAt int
	err      error
	looks    int
}

func (c *scriptedContext) Err() error {
	c.looks++
	if c.looks >= c.cancelAt {
		return c.err
	}
	return nil
}

// bigDocument is an object holding `members` objects, each with an array of `items` numbers, so a
// cancel has to be noticed through member and array traversal.
func bigDocument(members, items int) []byte {
	var out strings.Builder
	out.WriteString(`{"apmap_version":"1.2","outer":[`)
	for m := 0; m < members; m++ {
		if m > 0 {
			out.WriteByte(',')
		}
		out.WriteString(`{"inner":[`)
		for i := 0; i < items; i++ {
			if i > 0 {
				out.WriteByte(',')
			}
			fmt.Fprintf(&out, "%d.5", i)
		}
		out.WriteString(`]}`)
	}
	out.WriteString(`]}`)
	return []byte(out.String())
}

// A full decode through the context entry point is the plain decode: same tree, same order, same
// literals, same unpaired-surrogate record, same refusals and error text.
func TestDecodeJSONContextEqualsDecodeJSONOnAFullDecode(t *testing.T) {
	documents := []string{
		`null`, `true`, `"x"`, `1e400`, `-0.0`, `12345678901234567890`, `[]`, `{}`,
		`{"b":1,"a":[1,2,{"z":null,"y":"\ud83d"}],"c":"ok\ud83d\ude00"}`,
		`{"a":"\ude00","b":"\\ud83d","c":"\ud83dx"}`,
		`{"dup":1,"dup":2}`,
		// Refusals, whose text is part of the contract.
		``, `{`, `[1,`, `{"a":}`, `{"a" 1}`, `{1:2}`, `[1,2] x`, `{} {}`, `[1]]`, `nul`, `"unterminated`,
	}
	for _, text := range documents {
		want, wantErr := DecodeJSON([]byte(text))
		got, gotErr := DecodeJSONContext(context.Background(), []byte(text))
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%q: value differs: %#v vs %#v", text, want, got)
		}
		if fmt.Sprint(wantErr) != fmt.Sprint(gotErr) {
			t.Errorf("%q: error differs: %v vs %v", text, wantErr, gotErr)
		}
	}
	//nolint:staticcheck // a nil context is documented as never cancelled
	if _, err := DecodeJSONContext(nil, []byte(`[1]`)); err != nil {
		t.Errorf("nil context: %v", err)
	}
}

// The unpaired-surrogate record is what SEM-A-1 reads; it must survive the context entry point.
func TestDecodeJSONContextKeepsTheUnpairedSurrogateRecord(t *testing.T) {
	value, err := DecodeJSONContext(context.Background(), []byte(`{"lone":"a\ud83d","fine":"\ud83d\ude00"}`))
	if err != nil {
		t.Fatal(err)
	}
	object := value.(*Object)
	if !object.HadUnpairedSurrogate("lone") || object.HadUnpairedSurrogate("fine") {
		t.Errorf("surrogate record lone=%v fine=%v", object.HadUnpairedSurrogate("lone"), object.HadUnpairedSurrogate("fine"))
	}
}

func TestDecodeJSONContextEqualsDecodeJSONOnEverySharedVector(t *testing.T) {
	root := mapperRoot(t)
	seen := 0
	for _, kind := range []string{"valid", "invalid"} {
		files, _ := filepath.Glob(filepath.Join(root, vectorRoot, kind, "*.apmap"))
		for _, path := range files {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want, wantErr := DecodeJSON(data)
			got, gotErr := DecodeJSONContext(context.Background(), data)
			if !reflect.DeepEqual(want, got) || fmt.Sprint(wantErr) != fmt.Sprint(gotErr) {
				t.Errorf("%s: DecodeJSONContext differs from DecodeJSON (%v vs %v)", path, wantErr, gotErr)
			}
			seen++
		}
	}
	if seen == 0 {
		t.Skip("no shared vectors found under " + filepath.Join(root, vectorRoot))
	}
}

func TestDecodeJSONContextRefusesACancelledContextBeforeReading(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	value, err := DecodeJSONContext(ctx, []byte(`this is not json`))
	if value != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("got (%v, %v), want (nil, context.Canceled): a cancelled context is the answer, not a syntax error", value, err)
	}
}

// The cancel arrives at the fourth look. The decoder must stop there: it may have read at most a
// few strides of tokens of a document that holds hundreds of thousands, and it returns the
// context's own error, not a syntax error and not a partial tree.
func TestDecodeJSONContextStopsWithinABoundedNumberOfTokens(t *testing.T) {
	data := bigDocument(40, 20000)
	for _, wantErr := range []error{context.Canceled, context.DeadlineExceeded} {
		ctx := &scriptedContext{Context: context.Background(), cancelAt: 4, err: wantErr}
		value, err := DecodeJSONContext(ctx, data)
		if value != nil || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (nil, %v)", value != nil, err, wantErr)
		}
		// One look before the first token, then one per stride: the 4th look is the cancel, and the
		// decoder must not have looked again (it would have, had it kept reading).
		if ctx.looks != 4 {
			t.Errorf("decoder looked at its context %d times, want exactly 4: it kept reading after the cancel", ctx.looks)
		}
	}
}

// A cancel is noticed through array elements at any depth, not only at the top of the document.
func TestDecodeJSONContextNoticesACancelInsideDeepNesting(t *testing.T) {
	deep := strings.Repeat(`[`, 3000) + `1` + strings.Repeat(`]`, 3000)
	ctx := &scriptedContext{Context: context.Background(), cancelAt: 3, err: context.Canceled}
	if _, err := DecodeJSONContext(ctx, []byte(deep)); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled from inside the nesting", err)
	}
	if ctx.looks != 3 {
		t.Errorf("looks = %d, want 3", ctx.looks)
	}
}

// A real deadline, against a document large enough that the full decode is far past it: the
// decode returns near the deadline, not at the end of the document.
func TestDecodeJSONContextReturnsNearARealDeadline(t *testing.T) {
	data := bigDocument(100, 20000)
	started := time.Now()
	if _, err := DecodeJSON(data); err != nil {
		t.Fatal(err)
	}
	full := time.Since(started)

	ctx, cancel := context.WithTimeout(context.Background(), full/10)
	defer cancel()
	started = time.Now()
	_, err := DecodeJSONContext(ctx, data)
	took := time.Since(started)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v after %v, want DeadlineExceeded", err, took)
	}
	if took > full/2 {
		t.Errorf("returned after %v of a %v full decode with a %v deadline: not prompt", took, full, full/10)
	}
}

// The library starts no goroutine: after a cancelled decode and a full one nothing is left running.
func TestDecodeJSONContextStartsNoGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx := &scriptedContext{Context: context.Background(), cancelAt: 2, err: context.Canceled}
	_, _ = DecodeJSONContext(ctx, bigDocument(4, 2000))
	_, _ = DecodeJSONContext(context.Background(), bigDocument(4, 2000))
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("goroutines went from %d to %d", before, after)
	}
}
