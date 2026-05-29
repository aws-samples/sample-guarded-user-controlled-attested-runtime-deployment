package tpm

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/exec"
	"strings"
	"time"

	"nitrotpm-backend/internal/models"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2_types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	kms_types "github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/fxamacker/cbor/v2"
	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
)

// based on this doc: https://aws.amazon.com/blogs/compute/validating-attestation-documents-produced-by-aws-nitro-enclaves/

type Client struct {
	DevicePath string
}

func NewClient(devicePath string) *Client {
	if devicePath == "" {
		devicePath = "/dev/tpm0"
	}
	log.Printf("Initializing TPM client with device path: %s", devicePath)
	return &Client{DevicePath: devicePath}
}

func (c *Client) IsAvailable() bool {
	_, err := os.Stat(c.DevicePath)
	available := err == nil
	log.Printf("TPM device availability check: %v", available)
	return available
}

func (c *Client) GetAttestationDocumentNative(userData, nonce, publicKey []byte) ([]byte, error) {
	log.Printf("Generating native attestation document (userData: %d bytes, nonce: %d bytes, publicKey: %d bytes)", len(userData), len(nonce), len(publicKey))

	rwc, err := os.OpenFile(c.DevicePath, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to open TPM device: %w", err)
	}
	defer rwc.Close()

	tpm := transport.FromReadWriter(rwc)

	// Read PCR values from TPM
	pcrs := make(map[int][]byte)
	for i := 0; i < 24; i++ {
		pcrRead := tpm2.PCRRead{
			PCRSelectionIn: tpm2.TPMLPCRSelection{
				PCRSelections: []tpm2.TPMSPCRSelection{
					{
						Hash:      tpm2.TPMAlgSHA384,
						PCRSelect: tpm2.PCClientCompatible.PCRs(uint(i)),
					},
				},
			},
		}
		resp, err := pcrRead.Execute(tpm)
		if err == nil && len(resp.PCRValues.Digests) > 0 {
			pcrs[i] = resp.PCRValues.Digests[0].Buffer
		}
	}

	// Create attestation document structure
	doc := map[string]interface{}{
		"module_id":     "nitrotpm",
		"timestamp":     time.Now().Unix(),
		"digest":        "SHA384",
		"nitrotpm_pcrs": pcrs,
	}

	if userData != nil {
		doc["user_data"] = userData
	}
	if nonce != nil {
		doc["nonce"] = nonce
	}
	if publicKey != nil {
		doc["public_key"] = publicKey
	}

	// Get EK certificate from TPM
	// if instanceId, err := getInstanceId(); err == nil {
	// 	if ekCert, err := c.getTPMEKCertificate(instanceId, "rsa-2048", "der"); err == nil {
	// 		doc["certificate"] = ekCert
	// 		log.Printf("Added EK certificate (%d bytes)", len(ekCert))
	// 	} else {
	// 		log.Printf("Warning: failed to get EK certificate: %v", err)
	// 	}

	// 	if caBundle, err := c.getTPMCABundle(instanceId); err == nil && len(caBundle) > 0 {
	// 		doc["cabundle"] = caBundle
	// 		log.Printf("Added CA bundle (%d certificates)", len(caBundle))
	// 	} else {
	// 		log.Printf("Warning: failed to get CA bundle: %v", err)
	// 	}
	// } else {
	// 	log.Printf("Warning: failed to get instance ID: %v", err)
	// }

	// Encode as CBOR
	cborData, err := cbor.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("failed to encode CBOR: %w", err)
	}

	log.Printf("Native attestation document generated successfully (%d bytes)", len(cborData))
	return cborData, nil
}

func (c *Client) GetAttestationDocument(userData, nonce, publicKey []byte) ([]byte, error) {
	log.Printf("Generating attestation document (userData: %d bytes, nonce: %d bytes, publicKey: %d bytes)", len(userData), len(nonce), len(publicKey))

	if os.Getenv("ENVIRONMENT") == "dev" {
		log.Printf("Dev mode: returning mock attestation document")
		return getMockAttestationDocument(userData, nonce, publicKey)
	}

	// Generate RSA key pair if no public key provided
	if len(publicKey) < 1 {
		log.Printf("No public key provided, generating RSA key pair")
		privKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, fmt.Errorf("failed to generate RSA key: %w", err)
		}
		publicKey, err = x509.MarshalPKIXPublicKey(&privKey.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal public key: %w", err)
		}
		log.Printf("Generated RSA key pair (public key: %d bytes)", len(publicKey))
	}

	args := []string{"/usr/bin/nitro-tpm-attest"}

	if len(publicKey) > 0 {
		keyFile, err := os.CreateTemp("", "pubkey-*.der")
		if err != nil {
			return nil, fmt.Errorf("failed to create temp key file: %w", err)
		}
		defer os.Remove(keyFile.Name())
		defer keyFile.Close()

		if _, err := keyFile.Write(publicKey); err != nil {
			return nil, fmt.Errorf("failed to write public key: %w", err)
		}
		keyFile.Close()

		args = append(args, "--public-key", keyFile.Name())
	}

	if userData != nil {
		userFile, err := os.CreateTemp("", "userdata-*")
		if err != nil {
			return nil, fmt.Errorf("failed to create temp user file: %w", err)
		}
		defer os.Remove(userFile.Name())
		defer userFile.Close()

		if _, err := userFile.Write(userData); err != nil {
			return nil, fmt.Errorf("failed to write user data: %w", err)
		}
		userFile.Close()

		args = append(args, "--user-data", userFile.Name())
	}

	if nonce != nil {
		nonceFile, err := os.CreateTemp("", "nonce-*")
		if err != nil {
			return nil, fmt.Errorf("failed to create temp nonce file: %w", err)
		}
		defer os.Remove(nonceFile.Name())
		defer nonceFile.Close()

		if _, err := nonceFile.Write(nonce); err != nil {
			return nil, fmt.Errorf("failed to write nonce: %w", err)
		}
		nonceFile.Close()

		args = append(args, "--nonce", nonceFile.Name())
	}

	var output []byte
	var err error
	retryDelays := []time.Duration{5, 10, 30, 45, 60}

	for i := 0; ; i++ {
		cmd := exec.Command(args[0], args[1:]...)
		log.Printf("Executing nitro-tpm-attest command")
		output, err = cmd.CombinedOutput()

		if err == nil || !strings.Contains(string(output), "Device or resource busy") || i >= len(retryDelays) {
			break
		}
		log.Printf("Device busy, retrying in %ds...", retryDelays[i])
		time.Sleep(retryDelays[i] * time.Second)
	}

	if err != nil {
		log.Printf("nitro-tpm-attest failed: %v, output: %s", err, string(output))
		return nil, fmt.Errorf("nitro-tpm-attest failed: %w, output: %s", err, string(output))
	}
	// _, _, err = GenerateKMSKey(output)
	// if err != nil {
	// 	log.Printf("Failed to generate KMS key: %v", err)
	// 	// return nil, fmt.Errorf("failed to generate KMS key: %w", err)
	// }
	log.Printf("Attestation document generated successfully (%d bytes)", len(output))
	return output, nil
}

func ParseAttestationDocument(docBytes []byte) (*models.AttestationDocument, error) {
	log.Printf("Parsing attestation document (%d bytes)", len(docBytes))
	var parsed interface{}
	if err := cbor.Unmarshal(docBytes, &parsed); err != nil {
		log.Printf("Failed to parse CBOR: %v", err)
		return nil, fmt.Errorf("failed to parse CBOR: %w", err)
	}

	var doc map[interface{}]interface{}

	// Handle different CBOR structures
	if list, ok := parsed.([]interface{}); ok && len(list) > 2 {
		// If it's a list, the attestation document is in item 2
		if err := cbor.Unmarshal(list[2].([]byte), &doc); err != nil {
			return nil, fmt.Errorf("failed to parse attestation document: %w", err)
		}
	} else if docMap, ok := parsed.(map[interface{}]interface{}); ok {
		doc = docMap
	} else {
		return nil, fmt.Errorf("unexpected CBOR structure: %T", parsed)
	}

	result := &models.AttestationDocument{
		ModuleID:  getString(doc, "module_id", "Unknown"),
		Timestamp: getInt64(doc, "timestamp", time.Now().Unix()),
		Digest:    getString(doc, "digest", "SHA384"),
		PCRs:      make(map[string]string),
	}

	// Parse PCRs
	if pcrs, ok := doc["nitrotpm_pcrs"].(map[interface{}]interface{}); ok {
		for k, v := range pcrs {
			key := fmt.Sprintf("%v", k)
			if str, ok := v.(string); ok {
				// Convert base64 to hex
				if data, err := base64.StdEncoding.DecodeString(str); err == nil {
					result.PCRs[key] = fmt.Sprintf("%x", data)
				} else {
					result.PCRs[key] = str
				}
			} else if bytes, ok := v.([]byte); ok {
				result.PCRs[key] = fmt.Sprintf("%x", bytes)
			}
		}
	}

	log.Printf("Attestation document parsed successfully (PCRs: %d)", len(result.PCRs))

	// Encode certificate and cabundle
	if cert, ok := doc["certificate"].([]byte); ok {
		result.Certificate = base64.StdEncoding.EncodeToString(cert)
	}

	if cabundle, ok := doc["cabundle"].([]interface{}); ok {
		for _, cert := range cabundle {
			if certBytes, ok := cert.([]byte); ok {
				result.CABundle = append(result.CABundle, base64.StdEncoding.EncodeToString(certBytes))
			}
		}
	}

	if pubKey, ok := doc["public_key"].([]byte); ok {
		result.PublicKey = base64.StdEncoding.EncodeToString(pubKey)
	}

	if userData, ok := doc["user_data"].([]byte); ok {
		result.UserData = base64.StdEncoding.EncodeToString(userData)
	}

	if nonce, ok := doc["nonce"].([]byte); ok {
		result.Nonce = base64.StdEncoding.EncodeToString(nonce)
	}

	// Parse certificate
	return result, nil
}

func GenerateKMSKey(attestationDoc []byte) ([]byte, []byte, error) {
	keyArn := "arn:aws:kms:us-east-1:XXXXX:key/XXXXXXXX"

	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	log.Printf("Generating KMS data key with attestation doc (%d bytes)", len(attestationDoc))

	client := kms.NewFromConfig(cfg)
	resp, err := client.GenerateDataKey(context.Background(), &kms.GenerateDataKeyInput{
		KeyId:   &keyArn,
		KeySpec: kms_types.DataKeySpecAes256,
		Recipient: &kms_types.RecipientInfo{
			AttestationDocument:    attestationDoc,
			KeyEncryptionAlgorithm: kms_types.KeyEncryptionMechanismRsaesOaepSha256,
		},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate KMS key: %w", err)
	}

	log.Printf("KMS data key generated successfully")
	return resp.Plaintext, resp.CiphertextForRecipient, nil
}

func (c *Client) getTPMEKCertificate(instanceId, keyType, keyFormat string) ([]byte, error) {
	cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(os.Getenv("AWS_REGION")))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}
	client := ec2.NewFromConfig(cfg)
	resp, err := client.GetInstanceTpmEkPub(context.Background(), &ec2.GetInstanceTpmEkPubInput{
		InstanceId: &instanceId,
		KeyType:    ec2_types.EkPubKeyType(keyType),
		KeyFormat:  ec2_types.EkPubKeyFormat(keyFormat),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get EK from AWS API: %w", err)
	}
	return []byte(*resp.KeyValue), nil
}

func (c *Client) getTPMCABundle(instanceId string) ([]interface{}, error) {
	cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(os.Getenv("AWS_REGION")))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}
	client := ec2.NewFromConfig(cfg)
	resp, err := client.GetInstanceTpmEkPub(context.Background(), &ec2.GetInstanceTpmEkPubInput{
		InstanceId: &instanceId,
		KeyType:    ec2_types.EkPubKeyTypeRsa2048,
		KeyFormat:  ec2_types.EkPubKeyFormatDer,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get CA bundle from AWS API: %w", err)
	}
	var caBundle []interface{}
	if resp.KeyValue != nil {
		caBundle = append(caBundle, []byte(*resp.KeyValue))
	}
	return caBundle, nil
}

func getString(m map[interface{}]interface{}, key, defaultValue string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return defaultValue
}

func getInt64(m map[interface{}]interface{}, key string, defaultValue int64) int64 {
	if v, ok := m[key]; ok {
		switch val := v.(type) {
		case int64:
			return val
		case int:
			return int64(val)
		case uint64:
			return int64(val)
		}
	}
	return defaultValue
}

func parseCertificateChain(doc *models.AttestationDocument) error {
	var certs []models.CertificateInfo

	// Parse AWS Nitro Root CA
	if rootInfo, err := parseRootCA(); err == nil {
		certs = append(certs, rootInfo)
	}

	// Parse main certificate
	if doc.Certificate != "" {
		certBytes, err := base64.StdEncoding.DecodeString(doc.Certificate)
		if err != nil {
			return fmt.Errorf("failed to decode certificate: %w", err)
		}
		if info, err := parseCertificate(certBytes, "CERTIFICATE"); err == nil {
			certs = append(certs, info)
		}
	}

	// Parse CA bundle
	for i, certB64 := range doc.CABundle {
		certBytes, err := base64.StdEncoding.DecodeString(certB64)
		if err != nil {
			continue
		}
		name := fmt.Sprintf("CA_BUNDLE_%d", i+1)
		if info, err := parseCertificate(certBytes, name); err == nil {
			certs = append(certs, info)
		}
	}

	doc.CertificateChain = certs
	return nil
}

func parseRootCA() (models.CertificateInfo, error) {
	pemData, err := os.ReadFile("aws_nitro_root.pem")
	if err != nil {
		return models.CertificateInfo{}, err
	}

	cmd := exec.Command("openssl", "x509", "-in", "aws_nitro_root.pem",
		"-noout", "-subject", "-issuer", "-dates", "-ext", "keyUsage,basicConstraints")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return models.CertificateInfo{}, err
	}
	info := parseCertOutput(string(output), "AWS_NITRO_ROOT_CA")
	info.PEM = string(pemData)
	return info, nil
}

func parseCertificate(certBytes []byte, name string) (models.CertificateInfo, error) {
	tmpFile, err := os.CreateTemp("", "cert-*.der")
	if err != nil {
		return models.CertificateInfo{}, err
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	if _, err := tmpFile.Write(certBytes); err != nil {
		return models.CertificateInfo{}, err
	}
	tmpFile.Close()

	cmd := exec.Command("openssl", "x509", "-in", tmpFile.Name(), "-inform", "DER",
		"-noout", "-subject", "-issuer", "-dates", "-ext", "keyUsage,basicConstraints")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return models.CertificateInfo{}, fmt.Errorf("openssl failed: %w", err)
	}

	cmd = exec.Command("openssl", "x509", "-in", tmpFile.Name(), "-inform", "DER")
	pemData, err := cmd.Output()
	if err != nil {
		return models.CertificateInfo{}, fmt.Errorf("pem conversion failed: %w", err)
	}

	info := parseCertOutput(string(output), name)
	info.PEM = string(pemData)
	return info, nil
}

func parseCertOutput(output, name string) models.CertificateInfo {
	info := models.CertificateInfo{Name: name}
	lines := splitLines(output)

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if len(line) > 8 && line[:8] == "subject=" {
			info.Subject = line[8:]
		} else if len(line) > 7 && line[:7] == "issuer=" {
			info.Issuer = line[7:]
		} else if len(line) > 10 && line[:10] == "notBefore=" {
			info.NotBefore = line[10:]
		} else if len(line) > 9 && line[:9] == "notAfter=" {
			info.NotAfter = line[9:]
		} else if line == "X509v3 Key Usage:" && i+1 < len(lines) {
			info.KeyUsage = trimSpace(lines[i+1])
		} else if line == "X509v3 Basic Constraints:" && i+1 < len(lines) {
			info.BasicConstraints = trimSpace(lines[i+1])
		}
	}

	return info
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

type ValidationResult struct {
	Valid                   bool   `json:"valid"`
	SignatureVerified       bool   `json:"signature_verified"`
	ChainToRoot             bool   `json:"chain_to_root"`
	ValidityPeriod          bool   `json:"validity_period"`
	TrustedRoot             bool   `json:"trusted_root"`
	IntermediatesValid      bool   `json:"intermediates_valid"`
	RootFingerprint         string `json:"root_fingerprint"`
	COSESignature           bool   `json:"cose_signature"`
	SyntacticalValidation   bool   `json:"syntactical_validation"`
	SemanticValidation      bool   `json:"semantic_validation"`
	CryptographicValidation bool   `json:"cryptographic_validation"`
	ErrorMessage            string `json:"error_message,omitempty"`
	VerifiedChains          int    `json:"verified_chains"`
}

func VerifyCOSESign1(coseData []byte, doc *models.AttestationDocument) (bool, string) {
	// https://aws.amazon.com/blogs/compute/validating-attestation-documents-produced-by-aws-nitro-enclaves/
	var coseArray []interface{}
	msg := ""
	// Syntactical validation
	// Leverage CBOR Library to parse the data and verify
	if err := cbor.Unmarshal(coseData, &coseArray); err != nil {
		log.Printf("Failed to parse COSE_Sign1: %v", err)
		return false, err.Error()
	}
	//Perform manual checks 1- 8 with coseArray directly
	// Basic - Check if this is an array of exactly 4 items
	if len(coseArray) != 4 {
		msg = "Invalid COSE_Sign1 structure"
		log.Printf("%s", msg)
		return false, msg
	}
	// #1 Check if next item is a byte stream of 4 bytes
	if coseData[1] != 0x44 {
		msg = "Invalid COSE_Sign1 structure -- Headers #1"
		log.Printf("%s", msg)
		return false, msg
	}
	// #2 Check is fist item if byte stream is a map with 1 item
	if coseData[2] != 0xA1 {
		msg = "Invalid COSE_Sign1 structure -- Headers #2"
		log.Printf("%s", msg)
		return false, msg
	}

	// #3Check that the first key of the map is 0x01
	if coseData[3] != 0x01 {
		msg = "Invalid COSE_Sign1 structure -- Headers #3"
		log.Printf("%s", msg)
		return false, msg
	}
	// #4 Check that value of the the first key of the map is -35 (P-384 curve)
	if coseData[4] != 0x38 && coseData[5] != 0x22 {
		msg = "Invalid COSE_Sign1 structure -- Headers #4"
		log.Printf("%s", msg)
		return false, msg
	}
	// #5 Check that next item is a map of 0 items
	if coseData[6] != 0xA0 {
		msg = "Invalid COSE_Sign1 structure -- Headers #5"
		log.Printf("%s", msg)
		return false, msg
	}
	// #6 Check that the next item is a byte stream and the size is a 16-bit number (dec. 25)
	if coseData[7] != 0x59 {
		msg = "Invalid COSE_Sign1 structure -- Headers #6"
		log.Printf("%s", msg)
		return false, msg
	}

	// #7Check that the item after the payload is a byte stream and the size is 16-bit number (dec. 24)
	payloadSize := uint16(coseData[8])<<8 + uint16(coseData[9])
	if coseData[9+payloadSize+1] != 0x58 {
		msg = "Invalid COSE_Sign1 structure -- Headers #7"
		log.Printf("%s", msg)
		return false, msg
	}
	// #8 Check size of the signature is exactly 96 bytes
	if coseData[9+payloadSize+1+1] != 96 {
		msg = "Invalid Cose_Sign1 structure -- Headers #8"
		log.Printf("%s", msg)
		return false, msg
	}

	protectedHeaders, _ := coseArray[0].([]byte)
	// Skip item 2, un-protected-headers expected to be empty
	// emptySection, _ := coseArray[1].([]byte)
	payload, _ := coseArray[2].([]byte)
	signature, _ := coseArray[3].([]byte)

	sigStructure := []interface{}{"Signature1", protectedHeaders, []byte{}, payload}
	sigBytes, err := cbor.Marshal(sigStructure)
	if err != nil {
		log.Printf("Failed to marshal Sig_structure: %v", err)
		return false, err.Error()
	}

	certBytes, err := base64.StdEncoding.DecodeString(doc.Certificate)
	if err != nil {
		log.Printf("Failed to decode certificate: %v", err)
		return false, err.Error()
	}

	cert, err := x509.ParseCertificate(certBytes)
	if err != nil {
		log.Printf("Failed to parse certificate: %v", err)
		return false, err.Error()
	}

	pubKey, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		msg = "Certificate does not contain ECDSA public key"
		log.Printf("%s", msg)
		return false, msg
	}

	hash := sha512.Sum384(sigBytes)
	r := new(big.Int).SetBytes(signature[:len(signature)/2])
	s := new(big.Int).SetBytes(signature[len(signature)/2:])

	return ecdsa.Verify(pubKey, hash[:], r, s), msg
}

func VerifyCertificateChain(doc *models.AttestationDocument, coseData []byte) (*ValidationResult, error) {
	result := &ValidationResult{}

	if doc.Certificate == "" || len(doc.CABundle) == 0 {
		result.ErrorMessage = "missing certificates"
		return result, fmt.Errorf("missing certificates")
	}

	result.SyntacticalValidation = len(coseData) > 0
	if len(coseData) > 0 {
		var errorMsg string
		result.COSESignature, errorMsg = VerifyCOSESign1(coseData, doc)
		log.Printf("%s", errorMsg)
	}

	rootPEM, err := os.ReadFile("aws_nitro_root.pem")
	if err != nil {
		result.ErrorMessage = "failed to load root CA"
		return result, err
	}
	rootBlock, _ := pem.Decode(rootPEM)
	rootCert, err := x509.ParseCertificate(rootBlock.Bytes)
	if err != nil {
		result.ErrorMessage = "failed to parse root CA"
		return result, err
	}
	fingerprint := sha256.Sum256(rootCert.Raw)
	result.RootFingerprint = hex.EncodeToString(fingerprint[:])

	roots := x509.NewCertPool()
	roots.AddCert(rootCert)

	intermediates := x509.NewCertPool()
	intermediateCount := 0
	// Semantic validation
	certBytes, _ := base64.StdEncoding.DecodeString(doc.CABundle[0])
	firstCert, err := x509.ParseCertificate(certBytes)
	if !rootCert.Equal(firstCert) {
		msg := "first intermediate does not match root certificate"
		result.ErrorMessage = msg
		return result, fmt.Errorf("%s", msg)
	}
	firstFingerprint := sha256.Sum256(firstCert.Raw)
	firstFingerprintStr := hex.EncodeToString(firstFingerprint[:])
	rootFingerprintStr := hex.EncodeToString(fingerprint[:])
	// Fingerprint from https://docs.aws.amazon.com/enclaves/latest/user/verify-root.html#validation-process
	FINGERPRINT_HASH := "641a0321a3e244efe456463195d606317ed7cdcc3c1756e09893f3c68f79bb5b"
	if rootFingerprintStr != FINGERPRINT_HASH {
		msg := "fingerprint mismatch: root certificate fringerprint mismatch"
		result.ErrorMessage = msg
		return result, fmt.Errorf("%s", msg)
	} else if firstFingerprintStr != FINGERPRINT_HASH {
		msg := "fingerprint mismatch: first intermediate certificate fingerprint mismatch"
		result.ErrorMessage = msg
		return result, fmt.Errorf("%s", msg)
	} else {
		result.TrustedRoot = true
	}
	// Check timestamp is valid for cert
	now := time.Now()
	if now.Before(firstCert.NotBefore) || now.After(firstCert.NotAfter) {
		msg := "root certificate timestamp is not valid"
		result.ErrorMessage = msg
		return result, fmt.Errorf("%s", msg)
	}

	// Skip First cert expect it to match root pem and verified above
	for _, certB64 := range doc.CABundle[1:] {

		certBytes, _ := base64.StdEncoding.DecodeString(certB64)
		cert, err := x509.ParseCertificate(certBytes)
		now = time.Now()
		if !now.After(cert.NotBefore) && !now.Before(cert.NotAfter) {
			msg := "Intermediate Certificate Expired"
			result.ErrorMessage = msg
			return result, fmt.Errorf(msg)
		}
		if err == nil {
			intermediates.AddCert(cert)
			intermediateCount++
		}

	}

	result.IntermediatesValid = intermediateCount > 0

	leafBytes, _ := base64.StdEncoding.DecodeString(doc.Certificate)
	leafCert, err := x509.ParseCertificate(leafBytes)
	if err != nil {
		result.ErrorMessage = "failed to parse leaf certificate"
		return result, err
	}
	// Check that root cert is not expired
	now = time.Now()
	result.ValidityPeriod = now.After(leafCert.NotBefore) && now.Before(leafCert.NotAfter)

	result.SemanticValidation = result.TrustedRoot && result.IntermediatesValid && result.ValidityPeriod

	opts := x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
	}

	chains, err := leafCert.Verify(opts)
	if err == nil {
		result.Valid = true
		result.SignatureVerified = true
		result.ChainToRoot = true
		result.VerifiedChains = len(chains[0])
		result.CryptographicValidation = true
	} else {
		result.ErrorMessage = err.Error()
		result.CryptographicValidation = false
	}

	return result, err
}
func generateFakeCertificate() ([]byte, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Country:      []string{"US"},
			Organization: []string{"Fake CA"},
			CommonName:   "Fake Intermediate CA",
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return nil, err
	}

	return certDER, nil
}
func getMockAttestationDocument(userData, nonce, publicKey []byte) ([]byte, error) {
	doc := map[string]interface{}{
		"module_id": "i-1234567890abcdef0",
		"timestamp": time.Now().Unix(),
		"digest":    "SHA384",
		"nitrotpm_pcrs": map[string][]byte{
			"0":  []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
			"1":  []byte{0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11},
			"15": []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		},
		"certificate": []byte("mock-certificate"),
		"cabundle":    []interface{}{[]byte("mock-ca-cert")},
	}

	if publicKey != nil {
		doc["public_key"] = publicKey
	}
	if userData != nil {
		doc["user_data"] = userData
	}
	if nonce != nil {
		doc["nonce"] = nonce
	}

	return cbor.Marshal(doc)
}
