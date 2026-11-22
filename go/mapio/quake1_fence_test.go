package mapio

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"
)

// q1FenceMapText is q1MapText with Quake 1 fence textures (`{`-prefixed,
// alpha-masked, compiled by ericw-tools) on half the faces: AULIBS #15 through the
// public entry point. Before the fix q1map-to-apmap refused it with
// `fixture.map:5:31: expected texture name after face points`.
const q1FenceMapText = `{
"classname" "worldspawn"
"wad" "quake101.wad"
{
( 0 0 0 ) ( 0 1 0 ) ( 0 0 1 ) {fence 0 0 0 1 1
( 64 64 64 ) ( 64 64 65 ) ( 64 65 64 ) city2_1 0 0 0 1 1
( 0 0 0 ) ( 0 0 1 ) ( 1 0 0 ) {fence 0 0 0 1 1
( 64 64 64 ) ( 65 64 64 ) ( 64 64 65 ) city2_1 0 0 0 1 1
( 0 0 0 ) ( 1 0 0 ) ( 0 1 0 ) {grate1 0 0 0 1 1
( 64 64 64 ) ( 64 65 64 ) ( 65 64 64 ) city2_1 0 0 0 1 1
}
}
{
"classname" "info_player_start"
"origin" "32 32 24"
}
`

func TestQuake1FenceTexturesConvertAndRoundTrip(t *testing.T) {
	schema := schemaOrSkip(t)
	opts := Options{Validate: true, Schema: schema}

	document, forward := convertOrFail(t, "fixture.map", []byte(q1FenceMapText), "q1map-to-apmap", opts)
	if !forward.Validated {
		t.Error("validation did not run despite Validate: true")
	}
	for _, name := range []string{`"{fence"`, `"{grate1"`, `"city2_1"`} {
		if !bytes.Contains(document, []byte(name)) {
			t.Errorf("the APMap document does not carry the texture %s verbatim", name)
		}
	}

	text, _ := convertOrFail(t, "fixture.apmap", document, "apmap-to-q1map", opts)
	if string(text) != q1FenceMapText {
		t.Errorf("round trip changed the map\n got:\n%s\nwant:\n%s", text, q1FenceMapText)
	}

	// The control: the same map with every fence name made ordinary converts to
	// the same document but for those names and for what is derived from the
	// input bytes (the source hash and the content-derived ids), which are masked.
	control := strings.NewReplacer("{fence", "fence", "{grate1", "grate1").Replace(q1FenceMapText)
	controlDocument, _ := convertOrFail(t, "fixture.map", []byte(control), "q1map-to-apmap", opts)
	renamed := strings.NewReplacer(`"{fence"`, `"fence"`, `"{grate1"`, `"grate1"`).Replace(string(document))
	if maskInputDerived(renamed) != maskInputDerived(string(controlDocument)) {
		t.Error("the fence document differs from the ordinary-name control by more than the names")
	}
}

var inputDerived = regexp.MustCompile(`"(entity_id|brush_id|face_id|source_sha256)": ?"[^"]*"`)

func maskInputDerived(document string) string {
	return inputDerived.ReplaceAllString(document, `"$1":"*"`)
}

// A malformed brace in texture position is still refused through Convert, at the
// parser's position.
func TestQuake1LoneBraceTextureIsStillRefusedByConvert(t *testing.T) {
	direction, _ := LookupDirection("q1map-to-apmap")
	broken := strings.Replace(q1FenceMapText, "{fence 0 0 0 1 1", "{ 0 0 0 1 1", 1)
	_, _, err := Convert(context.Background(), direction, "broken.map", []byte(broken), Options{Validate: false})
	if err == nil {
		t.Fatal("Convert accepted a lone `{` in texture position")
	}
	if !strings.Contains(err.Error(), "broken.map:5:31: expected texture name after face points") {
		t.Errorf("error = %v, want the parser's positioned refusal", err)
	}
}
