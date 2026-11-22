package mapfile

import (
	"errors"
	"strings"
	"testing"
)

// Quake 1 "fence" textures (alpha-masked, compiled by ericw-tools) are named with a
// leading `{`: `{fence`, `{grate1`. In a face's texture position that `{` is part of
// the name, not a brace, and AULIBS #15 was the parser splitting it into a brace
// token and refusing the face. These tests pin the fix and the edges it must not
// widen: a `{` anywhere else, or a `{` that is not immediately followed by a name,
// is still the brace grammar it always was.

const fenceFace = "( -64 -64 -16 ) ( -64 -63 -16 ) ( -64 -64 -15 ) {fence 0 0 0 1 1\n"

// issue15Fixture is AULIBS #15's reproduction, byte for byte.
var issue15Fixture = "{\n\"classname\" \"worldspawn\"\n{\n" + strings.Repeat(fenceFace, 6) + "}\n}\n"

func TestParseNamedAcceptsIssue15FenceFixture(t *testing.T) {
	document, err := ParseNamed(issue15Fixture, "f.map")
	if err != nil {
		t.Fatalf("ParseNamed(issue #15 fixture) error = %v", err)
	}
	entities := document.Entities()
	if len(entities) != 1 {
		t.Fatalf("entities = %d, want 1", len(entities))
	}
	// No extra node: one key/value and one brush, exactly what the source holds.
	items := entities[0].Items()
	if len(items) != 2 {
		t.Fatalf("worldspawn items = %d, want 2 (one key/value, one brush)", len(items))
	}
	brushes := entities[0].Brushes()
	if len(brushes) != 1 {
		t.Fatalf("brushes = %d, want 1", len(brushes))
	}
	faces := brushes[0].Faces()
	if len(faces) != 6 {
		t.Fatalf("faces = %d, want 6", len(faces))
	}
	for i, face := range faces {
		if face.Texture() != "{fence" {
			t.Errorf("face %d texture = %q, want %q", i, face.Texture(), "{fence")
		}
		if face.TextureMode() != ModeClassic {
			t.Errorf("face %d mode = %q, want classic", i, face.TextureMode())
		}
		if face.Line() != strings.TrimSuffix(fenceFace, "\n") {
			t.Errorf("face %d line = %q, want %q", i, face.Line(), strings.TrimSuffix(fenceFace, "\n"))
		}
	}
	if diagnostics := document.ParseDiagnostics(); len(diagnostics) != 0 {
		t.Errorf("parse diagnostics = %v, want none", diagnostics)
	}
}

// The same map with an ordinary texture is the control the issue names.
func TestParseNamedOrdinaryTextureControl(t *testing.T) {
	document, err := ParseNamed(strings.ReplaceAll(issue15Fixture, "{fence", "sand"), "f.map")
	if err != nil {
		t.Fatalf("ParseNamed(sand control) error = %v", err)
	}
	if got := textureSet(allFaces(document)); len(got) != 1 || got["sand"] != 6 {
		t.Errorf("textures = %v, want sand x6", got)
	}
}

// mixedFenceMap holds ordinary, fence, liquid and sky names in Classic and Valve 220
// faces, every one written exactly as Write emits it, so the source is its own
// expected serialization.
const mixedFenceMap = `{
"classname" "worldspawn"
"wad" "{fences.wad"
"message" "{fence is a texture, not a brace"
{
( -64 -64 -16 ) ( -64 -63 -16 ) ( -64 -64 -15 ) {fence 0 0 0 1 1
( 64 64 16 ) ( 64 64 17 ) ( 64 65 16 ) sand 0 0 0 1 1
( -64 -64 -16 ) ( -64 -64 -15 ) ( -63 -64 -16 ) {grate1 16 -8 90 0.5 2
( 64 64 16 ) ( 65 64 16 ) ( 64 64 17 ) *water0 0 0 0 1 1
( -64 -64 -16 ) ( -63 -64 -16 ) ( -64 -63 -16 ) {_trellis 0 0 0 1 1
( 64 64 16 ) ( 64 65 16 ) ( 65 64 16 ) sky4 0 0 0 1 1
}
{
( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ) {fence [ 0 1 0 0 ] [ 0 0 -1 0 ] 0 1 1
( 64 64 64 ) ( 64 64 65 ) ( 64 65 64 ) {fence [ 0 1 0 0 ] [ 0 0 -1 0 ] 0 1 1
( 0 0 0 ) ( 0 0 1 ) ( 1 0 0 ) sand [ 1 0 0 0 ] [ 0 0 -1 0 ] 0 1 1
( 64 64 64 ) ( 65 64 64 ) ( 64 64 65 ) sand [ 1 0 0 0 ] [ 0 0 -1 0 ] 0 1 1
( 0 0 0 ) ( 1 0 0 ) ( 0 1 0 ) {fence [ 1 0 0 0 ] [ 0 -1 0 0 ] 0 1 1
( 64 64 64 ) ( 64 65 64 ) ( 65 64 64 ) {fence [ 1 0 0 0 ] [ 0 -1 0 0 ] 0 1 1
}
}
`

func TestFenceTexturesSurviveParseWriteReparse(t *testing.T) {
	first := mustParse(t, mixedFenceMap)

	want := map[string]int{"{fence": 5, "sand": 3, "{grate1": 1, "*water0": 1, "{_trellis": 1, "sky4": 1}
	got := textureSet(allFaces(first))
	if len(got) != len(want) {
		t.Errorf("textures = %v, want %v", got, want)
	}
	for name, count := range want {
		if got[name] != count {
			t.Errorf("texture %q count = %d, want %d (all: %v)", name, got[name], count, got)
		}
	}

	worldspawn := first.Entities()[0]
	if value := mustGet(t, worldspawn, "wad"); value != "{fences.wad" {
		t.Errorf("wad = %q, want %q", value, "{fences.wad")
	}
	if value := mustGet(t, worldspawn, "message"); value != "{fence is a texture, not a brace" {
		t.Errorf("message = %q", value)
	}
	// Three key/values and two brushes: a `{` inside a quoted value or a texture
	// name must never become a node of its own.
	if items := len(worldspawn.Items()); items != 5 {
		t.Errorf("worldspawn items = %d, want 5", items)
	}

	valve := worldspawn.Brushes()[1].Faces()[0]
	if valve.TextureMode() != ModeValve220 || valve.Texture() != "{fence" {
		t.Errorf("valve face = %q mode %q, want {fence valve220", valve.Texture(), valve.TextureMode())
	}

	written := mustWrite(t, first)
	if written != mixedFenceMap {
		t.Errorf("Write changed the spelling\n got:\n%s\nwant:\n%s", written, mixedFenceMap)
	}
	second := mustParse(t, written)
	if !first.Equal(second) {
		t.Error("parse -> write -> parse changed the model")
	}
	if again := mustWrite(t, second); again != written {
		t.Error("the second write differs from the first")
	}
}

// A fence name survives the token shapes that end an ordinary atom too: a comment,
// a tab, CRLF line ends, and a name written flush against the closing paren.
func TestFenceTextureTokenBoundaries(t *testing.T) {
	for _, testCase := range []struct {
		name string
		face string
	}{
		{"comment after the face", "( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ) {fence 0 0 0 1 1 // trailing\n"},
		{"comment flush against the name", "( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ) {fence//c\n0 0 0 1 1\n"},
		{"tab separated", "( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 )\t{fence\t0 0 0 1 1\n"},
		{"crlf", "( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ) {fence 0 0 0 1 1\r\n"},
		{"no space before the name", "( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ){fence 0 0 0 1 1\n"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			source := "{\n\"classname\" \"worldspawn\"\n{\n" + testCase.face + "}\n}\n"
			faces := allFaces(mustParse(t, source))
			if len(faces) != 1 || faces[0].Texture() != "{fence" {
				t.Fatalf("faces = %v, want one {fence face", textureSet(faces))
			}
		})
	}
}

// TestFenceSpellingDoesNotWidenTheBraceGrammar is T2: everything below was refused
// before the fix and is refused after it, at the same position with the same
// message. Only `{` immediately followed by a name, in a face's texture position,
// changed meaning.
func TestFenceSpellingDoesNotWidenTheBraceGrammar(t *testing.T) {
	const head = "{\n\"classname\" \"worldspawn\"\n{\n"
	const points = "( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ) " // 30 runes: the texture starts at column 31
	tests := []struct {
		name       string
		source     string
		wantLine   int
		wantColumn int
		wantMsg    string
	}{
		{"lone brace in texture position", head + points + "{ 0 0 0 1 1\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"brace then end of line", head + points + "{\nfence 0 0 0 1 1\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"brace at end of file", head + points + "{", 4, 31, "expected texture name after face points"},
		{"double brace", head + points + "{{fence 0 0 0 1 1\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"brace then quoted name", head + points + "{\"fence\" 0 0 0 1 1\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"brace then paren", head + points + "{( 0 0 0 1 1\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"brace then closing brace", head + points + "{}\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"brace then comment", head + points + "{// c\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"quoted texture stays refused", head + points + "\"sand\" 0 0 0 1 1\n}\n}\n", 4, 31, "expected texture name after face points"},
		{"fence name closed by a brace", head + points + "{fence} 0 0 0 1 1\n}\n}\n", 4, 37, "expected x texture offset"},
		{"fence name missing offsets", head + points + "{fence\n}\n}\n", 5, 1, "expected x texture offset"},
		{"brace-prefixed word opening a brush", head + "{fence\n}\n}\n", 4, 1, "expected brush face or brush end"},
		{"brace-prefixed word at entity level", "{fence\n}\n", 1, 2, "expected entity key/value or brush"},
		{"truncated brush after a fence face", head + points + "{fence 0 0 0 1 1\n", 4, 47, "unterminated brush"},
		{"unterminated entity after a fence brush", head + points + "{fence 0 0 0 1 1\n}\n", 5, 2, "unterminated entity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseNamed(tt.source, "fence.map")
			if err == nil {
				t.Fatal("ParseNamed() succeeded, want a refusal")
			}
			var parseErr *ParseError
			if !errors.As(err, &parseErr) {
				t.Fatalf("error %T %v is not a *ParseError", err, err)
			}
			if parseErr.Line != tt.wantLine || parseErr.Column != tt.wantColumn {
				t.Errorf("position = %d:%d, want %d:%d (error: %v)", parseErr.Line, parseErr.Column, tt.wantLine, tt.wantColumn, err)
			}
			if parseErr.Message != tt.wantMsg {
				t.Errorf("message = %q, want %q", parseErr.Message, tt.wantMsg)
			}
		})
	}
}
