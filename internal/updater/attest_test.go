package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/testing/ca"
)

func statement(digest string) []byte {
	return []byte(fmt.Sprintf(`{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":"avis","digest":{"sha256":%q}}],"predicateType":"https://slsa.dev/provenance/v1","predicate":{}}`, digest))
}

func TestSigstoreVerify(t *testing.T) {
	vs, err := ca.NewVirtualSigstore()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("the binary"))
	digest := hex.EncodeToString(sum[:])
	other := sha256.Sum256([]byte("another binary"))

	s := &Sigstore{Repo: "gopteran/avis", Workflow: "release.yml", trust: vs, noSCTs: true}
	const issuer = "https://token.actions.githubusercontent.com"
	san := "https://github.com/gopteran/avis/.github/workflows/release.yml@refs/tags/v0.1.0"

	attest := func(identity, issuer, digest string) *ca.TestEntity {
		e, err := vs.Attest(identity, issuer, statement(digest))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	if err := s.verifyEntity(attest(san, issuer, digest), digest, "v0.1.0"); err != nil {
		t.Fatalf("good attestation rejected: %v", err)
	}
	bad := map[string]struct {
		e      *ca.TestEntity
		tag    string
		digest string
	}{
		"other repo":     {attest("https://github.com/evil/avis/.github/workflows/release.yml@refs/tags/v0.1.0", issuer, digest), "v0.1.0", digest},
		"other workflow": {attest("https://github.com/gopteran/avis/.github/workflows/ci.yml@refs/tags/v0.1.0", issuer, digest), "v0.1.0", digest},
		"other tag":      {attest(san, issuer, digest), "v0.1.1", digest},
		"other issuer":   {attest(san, "https://accounts.example.com", digest), "v0.1.0", digest},
		"other file":     {attest(san, issuer, hex.EncodeToString(other[:])), "v0.1.0", digest},
	}
	for name, c := range bad {
		if err := s.verifyEntity(c.e, c.digest, c.tag); err == nil {
			t.Errorf("%s: attestation accepted", name)
		}
	}
	if err := s.Verify(nil, []byte("not a bundle"), digest, "v0.1.0"); err == nil { //nolint:staticcheck
		t.Error("garbage bundle accepted")
	}
}
