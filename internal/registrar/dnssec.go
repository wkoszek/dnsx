package registrar

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// DNSSECRegistrar is an optional capability. Registrars that can publish DS
// records at the parent zone implement it; the rest are simply not asserted
// to it, so no stub methods are needed.
type DNSSECRegistrar interface {
	Registrar
	GetDSRecords(ctx context.Context, domain string) ([]DSRecord, error)
	AddDSRecord(ctx context.Context, domain string, ds DSRecord) (*DSResult, error)
	DeleteDSRecord(ctx context.Context, domain, keyTag string) error
}

// DSRecord is the delegation-signer material that has to appear at the parent
// zone for a signed zone to actually validate.
type DSRecord struct {
	KeyTag     string
	Algorithm  string
	DigestType string
	Digest     string
}

type DSResult struct {
	Domain string
	Status string // "created", "exists", "error"
	Record DSRecord
	Error  string
}

func (d DSRecord) String() string {
	return fmt.Sprintf("%s %s %s %s", d.KeyTag, d.Algorithm, d.DigestType, d.Digest)
}

// digestHexLen maps a DS digest type to its exact hex-encoded length. A digest
// of the wrong length is the most common way to publish a DS that cannot match
// the zone's DNSKEY -- which takes the domain dark for validating resolvers.
var digestHexLen = map[string]int{
	"1": 40, // SHA-1
	"2": 64, // SHA-256
	"3": 64, // GOST R 34.11-94
	"4": 96, // SHA-384
}

var hexRe = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// Validate rejects DS material that cannot possibly be correct. This is the
// guardrail that matters: a bad DS record does not degrade gracefully, it
// makes the domain unresolvable everywhere DNSSEC is enforced.
func (d DSRecord) Validate() error {
	if _, err := strconv.ParseUint(d.KeyTag, 10, 16); err != nil {
		return fmt.Errorf("key tag %q is not a 16-bit unsigned integer", d.KeyTag)
	}

	alg, err := strconv.ParseUint(d.Algorithm, 10, 8)
	if err != nil {
		return fmt.Errorf("algorithm %q is not a number", d.Algorithm)
	}
	// 8 = RSASHA256, 13 = ECDSAP256SHA256, 14 = ECDSAP384SHA384, 15/16 = Ed25519/Ed448.
	switch alg {
	case 8, 10, 13, 14, 15, 16:
	default:
		return fmt.Errorf("algorithm %d is not one commonly accepted by TLD registries (8, 10, 13, 14, 15, 16)", alg)
	}

	want, ok := digestHexLen[d.DigestType]
	if !ok {
		return fmt.Errorf("digest type %q is not one of 1 (SHA-1), 2 (SHA-256), 3 (GOST), 4 (SHA-384)", d.DigestType)
	}
	if !hexRe.MatchString(d.Digest) {
		return fmt.Errorf("digest is not hexadecimal")
	}
	if len(d.Digest) != want {
		return fmt.Errorf("digest is %d hex chars, but digest type %s (%s) requires exactly %d",
			len(d.Digest), d.DigestType, digestTypeName(d.DigestType), want)
	}
	return nil
}

func digestTypeName(t string) string {
	switch t {
	case "1":
		return "SHA-1"
	case "2":
		return "SHA-256"
	case "3":
		return "GOST"
	case "4":
		return "SHA-384"
	}
	return "unknown"
}

// ParseDSRecord accepts either the four bare DS fields or a full presentation
// -format record, so the `ds` value that `tofu output dnssec_ds_records`
// prints can be pasted through verbatim:
//
//	2371 13 2 FDDC9DF6...
//	koszek.com. 3600 IN DS 2371 13 2 FDDC9DF6...
func ParseDSRecord(input string) (DSRecord, error) {
	fields := strings.Fields(input)

	// Drop everything up to and including a literal DS type token, if present.
	for i, f := range fields {
		if strings.EqualFold(f, "DS") {
			fields = fields[i+1:]
			break
		}
	}

	if len(fields) != 4 {
		return DSRecord{}, fmt.Errorf(
			"expected 4 DS fields (keytag algorithm digesttype digest), got %d in %q", len(fields), input)
	}

	ds := DSRecord{
		KeyTag:     fields[0],
		Algorithm:  fields[1],
		DigestType: fields[2],
		Digest:     strings.ToUpper(fields[3]),
	}
	if err := ds.Validate(); err != nil {
		return DSRecord{}, err
	}
	return ds, nil
}
