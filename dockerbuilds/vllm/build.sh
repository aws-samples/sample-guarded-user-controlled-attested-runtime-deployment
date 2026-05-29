#!/bin/bash
cd "$(dirname "$0")"
GOARCH=amd64 GOOS=linux go build -o download-s3 download-s3.go
chmod +x download-s3
cd temp/
../download-s3
#docker build -t vllm:slim -f Dockerfile.slim .
