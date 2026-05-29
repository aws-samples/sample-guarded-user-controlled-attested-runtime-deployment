package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"golang.org/x/crypto/pbkdf2"
)

type Config struct {
	BucketName string `json:"bucket_name"`
	KeyPath    string `json:"key_path"`
	ModelPath  string `json:"model_path"`
	Region     string `json:"region"`
	ModelId    string `json:"model_id"`
}

var decryptionKey []byte

func main() {
	ctx := context.Background()

	modelCfg, err := loadConfig("model_load.config", nil)
	if err != nil {
		log.Fatalf("failed to load model config: %v", err)
	}
	fmt.Printf("%+v\n", modelCfg)
	awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(modelCfg.Region))
	if err != nil {
		log.Fatalf("failed to load aws config: %v", err)
	}
	s3Client := s3.NewFromConfig(awsCfg)

	kmsClient := kms.NewFromConfig(awsCfg)

	if err := loadDecryptionKey(ctx, s3Client, kmsClient, modelCfg); err != nil {
		log.Fatalf("failed to load decryption key: %v", err)
	}

	outDir := "./model"
	if err := downloadModel(ctx, s3Client, modelCfg, outDir); err != nil {
		log.Fatalf("failed to download model: %v", err)
	}

	fmt.Println("Model downloaded successfully to", outDir)
}

func loadConfig(path string, password []byte) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) > 16 && string(data[:8]) == "Salted__" {
		if password == nil {
			return nil, fmt.Errorf("config is encrypted but no password provided")
		}
		data, err = decryptAES256CBC(data, password)
		if err != nil {
			return nil, fmt.Errorf("decrypt config: %w", err)
		}
	}
	cfg := &Config{}
	return cfg, json.Unmarshal(data, cfg)
}

func loadDecryptionKey(ctx context.Context, s3Client *s3.Client, kmsClient *kms.Client, cfg *Config) error {
	resp, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: ptr(cfg.BucketName),
		Key:    ptr(cfg.KeyPath),
	})
	if err != nil {
		return fmt.Errorf("get key from s3: %w", err)
	}
	defer resp.Body.Close()

	encryptedKey, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read key: %w", err)
	}

	// Generate RSA key pair for attestation
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("generate rsa key: %w", err)
	}

	publicKeyDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return fmt.Errorf("marshal public key: %w", err)
	}

	// Get attestation document from nitro-tpm-attest
	cmd := exec.Command("nitro-tpm-attest", "--public-key", "/dev/stdin")
	cmd.Stdin = strings.NewReader(string(publicKeyDER))
	attestationDoc, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("nitro-tpm-attest: %w", err)
	}

	// KMS decrypt with attestation document
	decrypted, err := kmsClient.Decrypt(ctx, &kms.DecryptInput{
		CiphertextBlob: encryptedKey,
		Recipient: &types.RecipientInfo{
			KeyEncryptionAlgorithm: types.KeyEncryptionMechanismRsaesOaepSha256,
			AttestationDocument:    attestationDoc,
		},
	})
	if err != nil {
		return fmt.Errorf("kms decrypt: %w", err)
	}

	// Decrypt CiphertextForRecipient using openssl cms
	privKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})

	// Write private key to temp file for openssl
	keyFile, err := os.CreateTemp("", "privkey*.pem")
	if err != nil {
		return fmt.Errorf("create temp key file: %w", err)
	}
	defer os.Remove(keyFile.Name())
	if _, err := keyFile.Write(privKeyPEM); err != nil {
		return fmt.Errorf("write temp key file: %w", err)
	}
	keyFile.Close()

	cmdCms := exec.Command("openssl", "cms", "-decrypt", "-inform", "DER", "-inkey", keyFile.Name())
	cmdCms.Stdin = bytes.NewReader(decrypted.CiphertextForRecipient)
	plaintext, err := cmdCms.Output()
	if err != nil {
		return fmt.Errorf("openssl cms decrypt: %w", err)
	}

	decryptionKey = plaintext
	return nil
}

func downloadModel(ctx context.Context, s3Client *s3.Client, cfg *Config, outDir string) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}

	paginator := s3.NewListObjectsV2Paginator(s3Client, &s3.ListObjectsV2Input{
		Bucket: ptr(cfg.BucketName),
		Prefix: ptr(cfg.ModelPath),
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("list objects: %w", err)
		}

		for _, obj := range page.Contents {
			key := *obj.Key
			name := strings.TrimPrefix(key, cfg.ModelPath)
			if name == "" {
				continue
			}
			
			if err := downloadFile(ctx, s3Client, cfg.BucketName, key, filepath.Join(outDir, name)); err != nil {
				return fmt.Errorf("download %s: %w", name, err)
			}
			fmt.Println("Downloaded:", name)
		}
	}
	return nil
}

func downloadFile(ctx context.Context, s3Client *s3.Client, bucket, key, outPath string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return err
	}

	resp, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: ptr(bucket),
		Key:    ptr(key),
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Decrypt if encrypted (openssl aes-256-cbc format)
	if len(data) > 16 && string(data[:8]) == "Salted__" {
		data, err = decryptAES256CBC(data, decryptionKey)
		if err != nil {
			return fmt.Errorf("decrypt: %w", err)
		}
	}

	return os.WriteFile(outPath, data, 0644)
}

func decryptAES256CBC(data, password []byte) ([]byte, error) {
	if len(data) < 16 || string(data[:8]) != "Salted__" {
		return nil, fmt.Errorf("invalid encrypted format")
	}

	salt := data[8:16]
	ciphertext := data[16:]

	// PBKDF2 with SHA256, 10000 iterations, 48 bytes (32 key + 16 iv)
	keyIV := pbkdf2.Key(password, salt, 10000, 48, sha256.New)
	key := keyIV[:32]
	iv := keyIV[32:48]

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	plaintext := make([]byte, len(ciphertext))
	mode.CryptBlocks(plaintext, ciphertext)

	// Remove PKCS7 padding
	padLen := int(plaintext[len(plaintext)-1])
	if padLen > aes.BlockSize || padLen == 0 {
		return nil, fmt.Errorf("invalid padding")
	}
	return plaintext[:len(plaintext)-padLen], nil
}

func ptr(s string) *string { return &s }
