package attestation

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"os"

	"github.com/fxamacker/cbor/v2"
)

const ExpectedRootFingerprint = "641a0321a3e244efe456463195d606317ed7cdcc3c1756e09893f3c68f79bb5b"

func Validate(payload string) error {
	coseData, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return fmt.Errorf("failed to decode base64: %w", err)
	}

	coseArray, payloadBytes, err := parseCOSE(coseData)
	if err != nil {
		return err
	}

	doc, err := parseAttestationDoc(payloadBytes)
	if err != nil {
		return err
	}

	leafCert, err := verifyCertChain(doc)
	if err != nil {
		return err
	}

	return verifyCOSESignature(coseArray, payloadBytes, leafCert)
}

func parseCOSE(data []byte) ([]interface{}, []byte, error) {
	var coseArray []interface{}
	if err := cbor.Unmarshal(data, &coseArray); err != nil {
		return nil, nil, fmt.Errorf("failed to parse COSE: %w", err)
	}
	if len(coseArray) != 4 {
		return nil, nil, fmt.Errorf("invalid COSE_Sign1 structure")
	}
	payloadBytes, ok := coseArray[2].([]byte)
	if !ok {
		return nil, nil, fmt.Errorf("invalid payload in COSE")
	}
	return coseArray, payloadBytes, nil
}

func parseAttestationDoc(payloadBytes []byte) (map[interface{}]interface{}, error) {
	var doc map[interface{}]interface{}
	if err := cbor.Unmarshal(payloadBytes, &doc); err != nil {
		return nil, fmt.Errorf("failed to parse attestation doc: %w", err)
	}
	return doc, nil
}

func verifyCertChain(doc map[interface{}]interface{}) (*x509.Certificate, error) {
	certBytes, ok := doc["certificate"].([]byte)
	if !ok {
		return nil, fmt.Errorf("missing certificate")
	}

	caBundle, ok := doc["cabundle"].([]interface{})
	if !ok || len(caBundle) == 0 {
		return nil, fmt.Errorf("missing CA bundle")
	}

	rootCert, err := loadRootCA()
	if err != nil {
		return nil, err
	}

	roots := x509.NewCertPool()
	roots.AddCert(rootCert)

	intermediates := x509.NewCertPool()
	for i, certI := range caBundle[1:] {
		certB, ok := certI.([]byte)
		if !ok {
			continue
		}
		cert, err := x509.ParseCertificate(certB)
		if err != nil {
			log.Printf("Failed to parse intermediate %d: %v", i, err)
			continue
		}
		intermediates.AddCert(cert)
	}

	leafCert, err := x509.ParseCertificate(certBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse leaf cert: %w", err)
	}

	_, err = leafCert.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
	})
	if err != nil {
		return nil, fmt.Errorf("certificate chain verification failed: %w", err)
	}

	return leafCert, nil
}

func loadRootCA() (*x509.Certificate, error) {
	rootPEM, err := os.ReadFile("aws_nitro_root.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to load root CA: %w", err)
	}
	rootBlock, _ := pem.Decode(rootPEM)
	rootCert, err := x509.ParseCertificate(rootBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse root CA: %w", err)
	}

	fingerprint := sha256.Sum256(rootCert.Raw)
	if hex.EncodeToString(fingerprint[:]) != ExpectedRootFingerprint {
		return nil, fmt.Errorf("root CA fingerprint mismatch")
	}

	return rootCert, nil
}

func verifyCOSESignature(coseArray []interface{}, payloadBytes []byte, leafCert *x509.Certificate) error {
	protectedHeaders, _ := coseArray[0].([]byte)
	signature, _ := coseArray[3].([]byte)

	sigStructure := []interface{}{"Signature1", protectedHeaders, []byte{}, payloadBytes}
	sigBytes, _ := cbor.Marshal(sigStructure)
	hash := sha512.Sum384(sigBytes)

	pubKey, ok := leafCert.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("certificate does not contain ECDSA key")
	}

	r := new(big.Int).SetBytes(signature[:len(signature)/2])
	s := new(big.Int).SetBytes(signature[len(signature)/2:])
	if !ecdsa.Verify(pubKey, hash[:], r, s) {
		return fmt.Errorf("COSE signature verification failed")
	}

	return nil
}
