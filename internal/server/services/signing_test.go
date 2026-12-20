package services

import (
	"bytes"
	"testing"
	"time"

	"terralist/internal/server/models/authority"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// testSigner is a signing identity an authority can hold the key of.
type testSigner struct {
	entity *openpgp.Entity
	// signedAt is when signatures are made, always within the key lifetime.
	signedAt time.Time
}

// newTestSigner generates a signing identity. With a positive lifetime its key
// has already expired, otherwise it never does.
//
// OpenPGP rejects keys and signatures dated in the future, so both are dated
// well in the past to stay valid when the wall clock is stepped back.
func newTestSigner(t *testing.T, lifetime time.Duration) *testSigner {
	t.Helper()

	created := time.Now().Add(-time.Hour)
	if lifetime > 0 {
		created = time.Now().Add(-2 * lifetime)
	}

	config := &packet.Config{
		Time:            func() time.Time { return created },
		KeyLifetimeSecs: uint32(lifetime.Seconds()),
	}

	entity, err := openpgp.NewEntity("Signer", "", "signer@example.com", config)
	if err != nil {
		t.Fatalf("could not generate key: %v", err)
	}

	return &testSigner{entity: entity, signedAt: created.Add(time.Second)}
}

// key returns the public key of the signer as an authority key.
func (s *testSigner) key(t *testing.T) authority.Key {
	t.Helper()

	var armored bytes.Buffer
	encoder, err := armor.Encode(&armored, openpgp.PublicKeyType, nil)
	if err != nil {
		t.Fatalf("could not armor key: %v", err)
	}
	if err := s.entity.Serialize(encoder); err != nil {
		t.Fatalf("could not serialize key: %v", err)
	}
	if err := encoder.Close(); err != nil {
		t.Fatalf("could not close armor: %v", err)
	}

	return authority.Key{KeyId: s.entity.PrimaryKey.KeyIdString(), AsciiArmor: armored.String()}
}

// sign returns a binary detached signature of the document.
func (s *testSigner) sign(t *testing.T, document []byte) []byte {
	t.Helper()

	var signature bytes.Buffer
	config := &packet.Config{Time: func() time.Time { return s.signedAt }}
	if err := openpgp.DetachSign(&signature, s.entity, bytes.NewReader(document), config); err != nil {
		t.Fatalf("could not sign: %v", err)
	}

	return signature.Bytes()
}
