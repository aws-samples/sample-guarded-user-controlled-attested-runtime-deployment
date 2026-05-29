package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"time"

	"nitrotpm-backend/internal/tpm"
)

// Standalone file to read and display the content of an attestation document from nitro cli tool.
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <attestation-file>\n", os.Args[0])
		os.Exit(1)
	}

	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	doc, err := tpm.ParseAttestationDocument(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing attestation: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=== Attestation Document ===")
	fmt.Printf("Module ID: %s\n", doc.ModuleID)
	fmt.Printf("Timestamp: %s\n", time.Unix(doc.Timestamp, 0).Format(time.RFC3339))
	fmt.Printf("Digest: %s\n", doc.Digest)

	fmt.Println("\n=== PCRs ===")
	for i := 0; i <= 23; i++ {
		key := fmt.Sprintf("%d", i)
		if val, ok := doc.PCRs[key]; ok {
			fmt.Printf("PCR %2s: %s\n", key, val)
		}
	}

	if doc.Nonce != "" {
		fmt.Println("\n=== Nonce ===")
		if decoded, err := base64.StdEncoding.DecodeString(doc.Nonce); err == nil {
			fmt.Printf("%s\n", string(decoded))
		} else {
			fmt.Printf("%s\n", doc.Nonce)
		}
	}

	if doc.PublicKey != "" {
		fmt.Println("\n=== Public Key ===")
		fmt.Printf("%s\n", doc.PublicKey)
	}

	if doc.UserData != "" {
		fmt.Println("\n=== User Data ===")
		if decoded, err := base64.StdEncoding.DecodeString(doc.UserData); err == nil {
			fmt.Printf("%s\n", string(decoded))
		} else {
			fmt.Printf("%s\n", doc.UserData)
		}
	}

	if doc.Certificate != "" {
		fmt.Println("\n=== Certificate ===")
		fmt.Printf("%s\n", doc.Certificate)
	}

	if len(doc.CABundle) > 0 {
		fmt.Println("\n=== CA Bundle ===")
		for i, cert := range doc.CABundle {
			fmt.Printf("Certificate %d:\n%s\n", i+1, cert)
		}
	}
}
