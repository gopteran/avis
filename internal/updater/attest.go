package updater

import (
	"context"
	"encoding/hex"
	"fmt"
	"regexp"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// Attestor checks that a GitHub build attestation proves the artifact with
// the given SHA-256 was built by the release workflow of the repo for tag.
type Attestor interface {
	Verify(ctx context.Context, bundleJSON []byte, sha256hex, tag string) error
}

const githubOIDCIssuer = "https://token.actions.githubusercontent.com"

// Sigstore verifies GitHub attestations (Sigstore bundles) with sigstore-go.
type Sigstore struct {
	Repo      string // "owner/name"
	Workflow  string // workflow file, e.g. "release.yml"
	CachePath string // TUF cache for the Sigstore trusted root

	trust  root.TrustedMaterial // set in tests
	noSCTs bool                 // tests: the virtual CA issues no SCTs
}

// Verify implements Attestor.
func (s *Sigstore) Verify(ctx context.Context, bundleJSON []byte, sha256hex, tag string) error {
	var b bundle.Bundle
	if err := b.UnmarshalJSON(bundleJSON); err != nil {
		return fmt.Errorf("attestation: %w", err)
	}
	return s.verifyEntity(&b, sha256hex, tag)
}

func (s *Sigstore) trustedMaterial() (root.TrustedMaterial, error) {
	if s.trust != nil {
		return s.trust, nil
	}
	opts := tuf.DefaultOptions()
	if s.CachePath != "" {
		opts = opts.WithCachePath(s.CachePath)
	}
	tr, err := root.FetchTrustedRootWithOptions(opts)
	if err != nil {
		return nil, fmt.Errorf("fetch Sigstore trusted root: %w", err)
	}
	return tr, nil
}

func (s *Sigstore) verifyEntity(entity verify.SignedEntity, sha256hex, tag string) error {
	digest, err := hex.DecodeString(sha256hex)
	if err != nil || len(digest) != 32 {
		return fmt.Errorf("attestation: bad digest %q", sha256hex)
	}
	trust, err := s.trustedMaterial()
	if err != nil {
		return err
	}
	opts := []verify.VerifierOption{verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1)}
	if !s.noSCTs {
		opts = append(opts, verify.WithSignedCertificateTimestamps(1))
	}
	v, err := verify.NewVerifier(trust, opts...)
	if err != nil {
		return err
	}
	san := fmt.Sprintf("^https://github\\.com/%s/\\.github/workflows/%s@refs/tags/%s$",
		regexp.QuoteMeta(s.Repo), regexp.QuoteMeta(s.Workflow), regexp.QuoteMeta(tag))
	id, err := verify.NewShortCertificateIdentity(githubOIDCIssuer, "", "", san)
	if err != nil {
		return err
	}
	_, err = v.Verify(entity, verify.NewPolicy(verify.WithArtifactDigest("sha256", digest), verify.WithCertificateIdentity(id)))
	if err != nil {
		return fmt.Errorf("attestation does not prove that %s built this file: %w", s.Repo, err)
	}
	return nil
}
