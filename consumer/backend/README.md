# Nitro TPM Backend - Go Implementation

This is a Go implementation of the Nitro TPM backend based on the Python requirements from the AWS sample repository.

## Features

- **Chat API**: OpenAI-compatible streaming chat interface with vLLM integration
- **TPM Operations**: TPM status checking, attestation document generation
- **Model Management**: Secure model download, decryption, and loading with KMS integration
- **TEE Environment**: Instance metadata and GPU information retrieval
- **WebSocket Support**: Real-time progress updates for long-running operations
- **AWS Integration**: S3, KMS, and EC2 metadata services

## Architecture

```
backend/
├── cmd/
│   └── main.go                 # Application entry point
├── internal/
│   ├── handlers/               # HTTP request handlers
│   │   ├── chat.go            # Ollama chat integration
│   │   ├── models.go          # Model management endpoints
│   │   └── tpm.go             # TPM and TEE operations
│   ├── models/                # Data structures
│   │   └── models.go          # Request/response models
│   ├── services/              # Business logic
│   │   └── model_manager.go   # Model encryption/decryption
│   ├── tpm/                   # TPM client
│   │   └── client.go          # TPM device interaction
│   └── websocket/             # WebSocket management
│       └── manager.go         # Real-time communication
└── go.mod                     # Go module definition
```

## API Endpoints

### Chat
- `GET /models` - List available Ollama models
- `POST /chat/stream` - Stream chat responses
- `GET /health` - Health check

### TPM & TEE
- `GET /tpm/status` - TPM device status
- `GET /tee/environment` - EC2 instance metadata
- `GET /tee/gpu` - GPU information
- `GET /attestation` - TPM attestation document

### Model Management
- `POST /models/download` - Download and decrypt model
- `POST /models/load` - Load model to Ollama
- `DELETE /models/:model_name` - Unload model
- `GET /models/status` - Model status

### WebSocket
- `/ws/model-loader/:client_id` - Model loading progress
- `/ws/model-owner/:client_id` - Model processing progress

## Dependencies

- **Gin**: HTTP web framework
- **AWS SDK v2**: AWS service integration
- **Gorilla WebSocket**: WebSocket support
- **CBOR**: Attestation document parsing
- **Crypto**: AES-GCM encryption/decryption

## Security Features

- TPM-based attestation for secure model decryption
- KMS integration with attestation documents
- AES-256-GCM encryption for model files
- PCR15 extension with model hashes
- Secure key deletion after use

## Usage

1. Install dependencies:
```bash
go mod tidy
```

2. Build the application:
```bash
go build -o nitrotpm-backend ./cmd
```

3. Run the server:
```bash
./nitrotpm-backend
```

The server will start on port 8000 by default.

## Environment Variables

- `OLLAMA_BASE_URL`: Ollama service URL (default: http://localhost:11434)
- `PORT`: Server port (default: 8000)

## Requirements

- Go 1.21+
- TPM 2.0 device at /dev/tpm0
- nitro-tpm-attest tool
- tpm2-tools for PCR operations
- OpenSSL for cryptographic operations
- nvidia-smi for GPU information (optional)