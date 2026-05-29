package services

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type ModelManager struct {
	s3Client   *s3.Client
	kmsClient  *kms.Client
	modelsDir  string
	vllmURL    string
}

func NewModelManager(s3Client *s3.Client, kmsClient *kms.Client) *ModelManager {
	modelsDir := "/mnt/instance-store/models"
	os.MkdirAll(modelsDir, 0755)
	
	return &ModelManager{
		s3Client:  s3Client,
		kmsClient: kmsClient,
		modelsDir: modelsDir,
		vllmURL:   "http://localhost:8000",
	}
}

func (m *ModelManager) DownloadAndDecryptModel(bucket, modelKey, datakeyKey, kmsKeyID string, attestationDoc []byte) (map[string]interface{}, error) {
	// Step 1: Download encrypted model
	tempFile, err := os.CreateTemp("", "encrypted-model-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer tempFile.Close()
	
	_, err = m.s3Client.GetObject(context.TODO(), &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(modelKey),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download model: %w", err)
	}
	
	// Step 2: Download encrypted datakey
	datakeyResp, err := m.s3Client.GetObject(context.TODO(), &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(datakeyKey),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download datakey: %w", err)
	}
	
	encryptedDatakey, err := io.ReadAll(datakeyResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read datakey: %w", err)
	}
	datakeyResp.Body.Close()
	
	// Step 3: Generate RSA key pair for attestation
	privateKeyPEM, publicKeyDER, err := m.generateRSAKeyPair()
	if err != nil {
		return nil, fmt.Errorf("failed to generate RSA key pair: %w", err)
	}
	
	// Step 4: Get attestation document with public key
	attestationDocWithKey, err := m.getAttestationWithKey(publicKeyDER)
	if err != nil {
		return nil, fmt.Errorf("failed to get attestation document: %w", err)
	}
	
	// Step 5: Decrypt datakey with KMS using attestation
	decryptResp, err := m.kmsClient.Decrypt(context.TODO(), &kms.DecryptInput{
		CiphertextBlob: encryptedDatakey,
		Recipient: &types.RecipientInfo{
			KeyEncryptionAlgorithm: types.KeyEncryptionMechanismRsaesOaepSha256,
			AttestationDocument:    attestationDocWithKey,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("KMS decrypt failed: %w", err)
	}
	
	// Step 6: Decrypt CMS envelope with private key
	datakey, err := m.decryptCMSEnvelope(decryptResp.CiphertextForRecipient, privateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt CMS envelope: %w", err)
	}
	
	// Step 7: Read and decrypt model
	encryptedModel, err := os.ReadFile(tempFile.Name())
	if err != nil {
		return nil, fmt.Errorf("failed to read encrypted model: %w", err)
	}
	
	decryptedModel, err := m.decryptModel(encryptedModel, datakey)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt model: %w", err)
	}
	
	// Step 8: Save decrypted model
	modelFilename := filepath.Base(modelKey)
	if filepath.Ext(modelFilename) == ".encrypted" {
		modelFilename = modelFilename[:len(modelFilename)-10]
	}
	
	modelPath := filepath.Join(m.modelsDir, modelFilename)
	if err := os.WriteFile(modelPath, decryptedModel, 0644); err != nil {
		return nil, fmt.Errorf("failed to save decrypted model: %w", err)
	}
	
	// Cleanup
	os.Remove(tempFile.Name())
	
	return map[string]interface{}{
		"status":     "success",
		"model_path": modelPath,
		"model_size": len(decryptedModel),
	}, nil
}

func (m *ModelManager) LoadModelToVLLM(modelPath, modelName string) (map[string]interface{}, error) {
	// Calculate SHA-384 hash for PCR15
	sha384Hash, err := m.calculateSHA384(modelPath)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate SHA384: %w", err)
	}
	
	// Extend PCR15 with SHA-384 hash
	if err := m.extendPCR15(sha384Hash); err != nil {
		return nil, fmt.Errorf("failed to extend PCR15: %w", err)
	}
	
	// For vLLM, we just need to make the model available in the models directory
	// vLLM loads models directly from HuggingFace or local paths
	
	return map[string]interface{}{
		"status":            "success",
		"model_name":        modelName,
		"model_path":        modelPath,
		"model_hash_sha384": sha384Hash,
		"pcr15_extended":    true,
	}, nil
}

func (m *ModelManager) generateRSAKeyPair() (privateKeyPEM string, publicKeyDER []byte, err error) {
	// Generate private key
	cmd := exec.Command("openssl", "genrsa")
	privateKeyBytes, err := cmd.Output()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate private key: %w", err)
	}
	privateKeyPEM = string(privateKeyBytes)
	
	// Generate public key in DER format
	cmd = exec.Command("openssl", "rsa", "-pubout", "-outform", "DER")
	cmd.Stdin = strings.NewReader(privateKeyPEM)
	publicKeyDER, err = cmd.Output()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate public key: %w", err)
	}
	
	return privateKeyPEM, publicKeyDER, nil
}

func (m *ModelManager) getAttestationWithKey(publicKeyDER []byte) ([]byte, error) {
	// Write public key to temp file
	tempFile, err := os.CreateTemp("", "pubkey-*.der")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()
	
	if _, err := tempFile.Write(publicKeyDER); err != nil {
		return nil, err
	}
	tempFile.Close()
	
	// Call nitro-tpm-attest
	cmd := exec.Command("nitro-tpm-attest", "--public-key", tempFile.Name())
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("nitro-tpm-attest failed: %w", err)
	}
	
	return output, nil
}

func (m *ModelManager) decryptCMSEnvelope(cmsData []byte, privateKeyPEM string) ([]byte, error) {
	// Write private key to temp file
	tempFile, err := os.CreateTemp("", "privkey-*.pem")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()
	
	if _, err := tempFile.WriteString(privateKeyPEM); err != nil {
		return nil, err
	}
	tempFile.Close()
	
	// Decrypt CMS envelope
	cmd := exec.Command("openssl", "cms", "-decrypt", "-inform", "DER", "-inkey", tempFile.Name())
	cmd.Stdin = bytes.NewReader(cmsData)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("CMS decrypt failed: %w", err)
	}
	
	return output, nil
}

func (m *ModelManager) decryptModel(encryptedData, key []byte) ([]byte, error) {
	if len(encryptedData) < 28 { // 12 (IV) + 16 (tag)
		return nil, fmt.Errorf("encrypted data too short")
	}
	
	iv := encryptedData[:12]
	authTag := encryptedData[len(encryptedData)-16:]
	ciphertext := encryptedData[12 : len(encryptedData)-16]
	
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	
	// Combine ciphertext and auth tag for GCM
	ciphertextWithTag := append(ciphertext, authTag...)
	
	plaintext, err := gcm.Open(nil, iv, ciphertextWithTag, nil)
	if err != nil {
		return nil, err
	}
	
	return plaintext, nil
}

func (m *ModelManager) calculateSHA256(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *ModelManager) calculateSHA384(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	
	hash := sha512.New384()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *ModelManager) extendPCR15(hash string) error {
	cmd := exec.Command("tpm2_pcrextend", fmt.Sprintf("15:sha384=%s", hash))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("PCR15 extend failed: %w", err)
	}
	return nil
}

