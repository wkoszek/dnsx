package registrar

import (
	"strings"
	"testing"
)

// The real koszek.com DS material, as emitted by `tofu output dnssec_ds_records`.
const (
	realDigest = "FDDC9DF61C63118A5FCB0287124023B4A6CA90BEB91941F1F54DF7A48C36EA0E"
	realDSLine = "koszek.com. 3600 IN DS 2371 13 2 " + realDigest
)

func TestParseDSRecord_BareFields(t *testing.T) {
	ds, err := ParseDSRecord("2371 13 2 " + realDigest)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ds.KeyTag != "2371" || ds.Algorithm != "13" || ds.DigestType != "2" {
		t.Errorf("wrong fields parsed: %+v", ds)
	}
	if ds.Digest != realDigest {
		t.Errorf("digest = %q, want %q", ds.Digest, realDigest)
	}
}

// The whole point of accepting a full record is that the tofu output can be
// pasted through without hand-editing, which is where transcription bugs come from.
func TestParseDSRecord_FullPresentationFormat(t *testing.T) {
	ds, err := ParseDSRecord(realDSLine)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ds.KeyTag != "2371" || ds.Algorithm != "13" || ds.DigestType != "2" || ds.Digest != realDigest {
		t.Errorf("full-record parse produced %+v", ds)
	}
}

func TestParseDSRecord_LowercaseDigestNormalized(t *testing.T) {
	ds, err := ParseDSRecord("2371 13 2 fddc9df61c63118a5fcb0287124023b4a6ca90beb91941f1f54df7a48c36ea0e")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ds.Digest != realDigest {
		t.Errorf("digest not upper-cased: %q", ds.Digest)
	}
}

// Each of these is a way to take a domain dark for validating resolvers, so
// each must be refused before it reaches the registrar API.
func TestParseDSRecord_Rejects(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"too few fields", "2371 13 2"},
		{"too many fields", "2371 13 2 " + realDigest + " extra"},
		{"empty", ""},
		{"non-numeric key tag", "abcd 13 2 " + realDigest},
		{"key tag over 16 bits", "70000 13 2 " + realDigest},
		{"unknown algorithm", "2371 99 2 " + realDigest},
		{"unknown digest type", "2371 13 9 " + realDigest},
		{"digest not hex", "2371 13 2 ZZZC9DF61C63118A5FCB0287124023B4A6CA90BEB91941F1F54DF7A48C36EA0E"},
		{"sha256 digest too short", "2371 13 2 FDDC9DF6"},
		{"sha1 length given as sha256", "2371 13 2 FDDC9DF61C63118A5FCB0287124023B4A6CA90B"},
		{"sha256 length given as sha1", "2371 13 1 " + realDigest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseDSRecord(tc.input); err == nil {
				t.Errorf("ParseDSRecord(%q) succeeded, want error", tc.input)
			}
		})
	}
}

func TestDSRecord_ValidateDigestLengths(t *testing.T) {
	sha1Digest := strings.Repeat("AB", 20)   // 40 hex chars
	sha384Digest := strings.Repeat("AB", 48) // 96 hex chars

	if len(sha1Digest) != 40 || len(sha384Digest) != 96 {
		t.Fatalf("test fixture wrong: sha1=%d sha384=%d", len(sha1Digest), len(sha384Digest))
	}

	if err := (DSRecord{"2371", "13", "1", sha1Digest}).Validate(); err != nil {
		t.Errorf("valid SHA-1 DS rejected: %v", err)
	}
	if err := (DSRecord{"2371", "14", "4", sha384Digest}).Validate(); err != nil {
		t.Errorf("valid SHA-384 DS rejected: %v", err)
	}
}

func TestDSRecord_String(t *testing.T) {
	got := DSRecord{"2371", "13", "2", realDigest}.String()
	want := "2371 13 2 " + realDigest
	if got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
