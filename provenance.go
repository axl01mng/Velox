package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// Public Sigstore trust material fetched via TUF at release preparation time.
// Never accept trust anchors, workflow names or signing keys from a release.
//
//go:embed signing/trusted_root.json
var trustedRoot []byte

const (
	repository = "axl01mng/Velox"
	workflow   = "https://github.com/" + repository + "/.github/workflows/windows-release.yml@refs/heads/main"
)

func verifyBuild(raw []byte, tag, commit string, digest [32]byte) error {
	var proof bundle.Bundle
	if err := proof.UnmarshalJSON(raw); err != nil {
		return err
	}
	material, err := root.NewTrustedRootFromJSON(trustedRoot)
	if err != nil {
		return err
	}
	verifier, err := verify.NewVerifier(material, verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1), verify.WithSignedCertificateTimestamps(1))
	if err != nil {
		return err
	}
	identity, err := verify.NewShortCertificateIdentity("https://token.actions.githubusercontent.com", "", workflow, "")
	if err != nil {
		return err
	}
	version := sha256.Sum256([]byte(tag + "\n"))
	policy := verify.NewPolicy(verify.WithArtifactDigests([]verify.ArtifactDigest{
		{Algorithm: "sha256", Digest: digest[:]},
		{Algorithm: "sha256", Digest: version[:]},
	}), verify.WithCertificateIdentity(identity))
	result, err := verifier.Verify(&proof, policy)
	if err != nil {
		return fmt.Errorf("signature: %w", err)
	}
	if result.Signature == nil || result.Signature.Certificate == nil {
		return errors.New("missing signing certificate")
	}
	cert := result.Signature.Certificate
	if cert.SourceRepositoryIdentifier != "1502362157" || cert.SourceRepositoryDigest != commit || cert.SourceRepositoryRef != "refs/heads/main" || cert.RunnerEnvironment != "github-hosted" {
		return errors.New("unexpected source or builder")
	}
	// The tag is a second signed subject to prevent relabelling an old binary.
	stmt := result.Statement
	if stmt == nil || stmt.GetPredicateType() != "https://slsa.dev/provenance/v1" || len(stmt.GetSubject()) != 2 {
		return errors.New("unexpected provenance")
	}
	expected := map[string]string{"Velox.exe": hex.EncodeToString(digest[:]), "version.txt": hex.EncodeToString(version[:])}
	for _, sub := range stmt.GetSubject() {
		want, ok := expected[sub.GetName()]
		if !ok || sub.GetDigest()["sha256"] != want {
			return errors.New("unexpected signed subject")
		}
		delete(expected, sub.GetName())
	}
	return nil
}
