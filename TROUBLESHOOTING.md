# Troubleshooting

## Environment & Configuration

### `.env` file not found or variables missing

Scripts source `../../.env` or `../.env` relative to their location. If you see errors like `ENCRYPT_KEY_ARN: unbound variable`, ensure the `.env` file exists at the repo root and all variables are populated.

```bash
cat $HOME/.env
# Verify ENCRYPT_KEY_ARN, MODEL_BUILDER_ACCOUNTID, and MODEL_CONSUMER_ACCOUNTID are set
```

### IMDS metadata token failures

Several scripts and applications fetch the instance identity document and `cross-account` tag from IMDS. If you see `Failed to get IMDS token` or empty `ACCOUNT_ID`:

- Ensure the instance was launched with `--metadata-options "InstanceMetadataTags=enabled"`.
- Verify the `cross-account` tag exists on the instance: `aws ec2 describe-tags --filters "Name=resource-id,Values=$(ec2-metadata -i | cut -d' ' -f2)"`.
- IMDS is only available on EC2 instances — these scripts will not work on a local machine.

---

## TPM & Attestation

### `/dev/tpm0` permission denied or device not found

The TPM device must be accessible to the containers. If you see `failed to open TPM device`:

- Verify the instance was launched with Nitro TPM enabled (`--tpm-support v2.0` in the AMI registration).
- Check device permissions: `ls -la /dev/tpm0 /dev/tpmrm0`. The `tpm` group (GID 814) must have read/write access.
- If running manually, ensure your user is in the `tpm` group: `sudo usermod -aG tpm $USER` and re-login.

### `nitro-tpm-attest` binary not found

The binary must be copied into each container's build context before `docker compose build`. If you see `exec: "nitro-tpm-attest": executable file not found`:

```bash
cd $(git rev-parse --show-toplevel)
for dir in consumer/backend/nitro-tpm-attest controlplane/backend/nitro-tpm-attest dockerbuilds/vllm/nitro-tpm-attest; do
  cp -v /usr/bin/nitro-tpm-attest "$dir"
done
```

Then rebuild the containers: `docker compose build`.

### `Device or resource busy` during attestation

The TPM device can only handle one request at a time. The consumer backend retries automatically with backoff (5s, 10s, 30s, 45s, 60s). If it still fails, check for other processes holding the TPM device:

```bash
fuser /dev/tpm0
```

### Attestation validation fails on the control plane

If the control plane sends a `shutdown` after receiving an attestation document:

- Verify `aws_nitro_root.pem` is present in the control plane backend's working directory. This file is required to validate the certificate chain.
- Check that the root certificate fingerprint matches the expected value in the Nitro Certificate [doc](https://docs.aws.amazon.com/enclaves/latest/user/verify-root.html#validation-process).
- Ensure the attestation document's certificate chain has not expired. Check CloudWatch logs for specific error messages like `certificate chain verification failed` or `COSE signature verification failed`.

---

## KMS & Encryption

### `AccessDeniedException` when calling KMS GenerateDataKey or Decrypt

This is the most common issue and usually means the KMS key policy does not allow the calling identity:

- During **model upload** (Builder Account): Ensure the Builder instance's IAM role has `kms:GenerateDataKey` permission on the `ENCRYPT_KEY_ARN`.
- During **model download** (Consumer Instance): The KMS Decrypt call includes a TPM attestation document. The KMS key policy must have a condition matching the PCR4 and PCR7 values from the AMI build. If you rebuilt the AMI, the PCR values changed — update the KMS key policy with the new values from `/mnt/image/pcr_measurements.json`.
- Verify the correct key ARN is being used: `echo $ENCRYPT_KEY_ARN`.

### `kms decrypt: failed` during vLLM container startup

The `download-s3` binary in the vLLM container performs KMS decrypt with an attestation document to get the data key. If this fails:

1. Check that the instance passed TPM attestation (look for `nitro-tpm-attest` errors in the logs).
2. Verify the KMS key policy PCR conditions match the running AMI's PCR values.
3. Ensure the Consumer instance's IAM role (`Guardian-Consumer`) has cross-account KMS decrypt permissions.

### `invalid encrypted format` or `invalid padding` during decryption

The model files and container images are encrypted with AES-256-CBC using OpenSSL's `Salted__` format. These errors indicate:

- The data key used for decryption doesn't match the one used for encryption (likely a KMS key mismatch).
- The file was corrupted during S3 upload/download.
- The file is not actually encrypted (missing `Salted__` header).

---

## Model Upload & Download

### `hf download` command not found

The Hugging Face CLI may not be in your PATH:

```bash
pip3 install huggingface_hub
# If still not found:
~/.local/bin/hf download ibm-granite/granite-4.0-h-1b --local-dir granite-4.0-h-1b --exclude ".*"
```

### S3 upload fails with `NoSuchBucket`

The upload scripts use the bucket name `nitrotpm-cross-account-<ACCOUNT_ID>`. This bucket is created by the CDK `ModelBuilderStack`. Verify:

```bash
aws s3 ls s3://nitrotpm-cross-account-$(aws sts get-caller-identity --query Account --output text)/
```

If the bucket doesn't exist, ensure the `ModelBuilderStack` CDK deployment completed successfully.

### Model download hangs or times out at boot

The `download-model.service` systemd unit runs before `docker-compose.service`. If the consumer instance appears stuck during boot:

- Check CloudWatch logs under `/aws/ec2/companyA` in the Model Builder Account for download progress.
- Verify the instance has network access to S3 (check security groups and route tables).
- Large models may take several minutes to download and decrypt.

---

## Container Images

### `docker compose build` fails

- Ensure Docker and Docker Compose plugin are installed: `docker compose version`.
- Verify the Nitro root certificate and `nitro-tpm-attest` binary are in each build context (steps 4 in the README).
- Check available disk space: the vLLM image with CUDA dependencies can be large.

### Container image upload/download fails

The `imagebuild/upload.sh` script saves all three images (`code-backend:slim`, `vllm:code`, `code-frontend`) into a single tar, compresses with zstd, encrypts, and uploads to S3. If this fails:

- Ensure all three images exist locally: `docker images | grep -E "code-backend|vllm|code-frontend"`.
- Check disk space — the uncompressed tar can be several GB.
- If the download side fails with `pigz -dc` errors, the archive may be corrupted or the decryption key is wrong. The `download.sh` script uses `pigz` for decompression but the upload uses `zstd` — ensure the consumer AMI has both tools installed.

---

## Control Plane

### Consumer backend cannot connect to control plane

If you see `Cannot start without controlplane connection` or `Failed to connect to controlplane at startup`:

- The consumer backend connects to `ws://controlplane.mymodel.any:8090/ws` by default (configurable via `CONTROLPLANE_WS_URL` env var).
- Verify DNS: `nslookup controlplane.mymodel.any` should resolve to the GuardianBuilder instance's public IP.
- Ensure the control plane is running: `docker compose ps` on the GuardianBuilder instance.
- Check that the GuardianBuilder's security group allows inbound TCP on port 8090 from the consumer instance's IP.

### Consumer backend shuts down immediately after connecting

The control plane sends a `shutdown` message if:

- The instance ID resolves to `unknown` (IMDS is unreachable).
- The `agent_type` field is missing from the registration message.
- Attestation validation fails (see [Attestation validation fails](#attestation-validation-fails-on-the-control-plane) above).

Check the control plane logs for messages like `send: shutdown (unknown instance ID)` or `attestation failed`.

### WebSocket reconnection loop

The consumer backend retries with exponential backoff (1s, 2s, 4s, 8s, 16s, 30s). If it exhausts all retries, it calls `OnShutdown` which exits the process. The vLLM WebSocket client retries every 5 seconds indefinitely. If you see constant `WS error: ... reconnecting...`:

- The control plane may have restarted — check its container status.
- Network connectivity may be intermittent — check security groups and DNS.

---

## AMI Build

### KIWI-ng build fails

- Ensure KIWI-ng is installed: `kiwi-ng --version`.
- The build requires root privileges (`sudo`).
- Check that `/mnt/image/` has sufficient disk space (at least 30 GB for the raw image).
- Repository access issues: the build pulls packages from Amazon Linux, NVIDIA, Docker, and Falco repos. Ensure the instance has internet access.

### `coldsnap upload` fails or times out

- Ensure `coldsnap` is installed and the IAM role has `ec2:ImportSnapshot` and related permissions.
- The upload can take several minutes for large images. Use `aws ec2 describe-import-snapshot-tasks` to check progress.

### PCR values don't match after AMI rebuild

Every AMI build produces different PCR values. After rebuilding:

1. Get the new values: `cat /mnt/image/pcr_measurements.json`
2. Update the KMS key policy with the new PCR4 and PCR7 values.
3. If you forget this step, consumer instances booting the new AMI will fail KMS decrypt with `AccessDeniedException`.

---

## Consumer Instance

### Instance boots but no services start

The AMI uses systemd services that run in order: `docker.service` → `download-model.service` → `docker-compose.service`. Check each:

```bash
# If you have SSM access (amazon-ssm-agent can be included in the AMI):
systemctl status download-model.service
systemctl status docker-compose.service
journalctl -u docker-compose.service -f
```

### Frontend not accessible at port 3001

- Verify the security group allows inbound TCP on port 3001.
- Check that all containers are running: `docker compose ps` in `/home/llm/`.
- The frontend depends on the backend, which depends on vLLM. If vLLM fails to start (e.g., GPU not available), the entire chain won't come up.

### GPU not detected / vLLM fails to start

- Ensure the instance type has an NVIDIA GPU (e.g., g5.8xlarge).
- Verify NVIDIA drivers are loaded: `nvidia-smi`.
- Check that the NVIDIA container toolkit is configured: `nvidia-ctk runtime configure --runtime=docker`.
- The docker-compose.yml reserves all GPUs — if none are available, the container won't start.

### Read-only filesystem errors

The AMI uses dm-verity and erofs for an immutable root filesystem. You cannot write to the root filesystem by design. Application data should use tmpfs mounts (already configured in docker-compose.yml for model files, cache, etc.).

---

## CloudWatch Logging

### No logs appearing in `/aws/ec2/companyA`

- The AMI uses OTEL for log forwarding. Check if the service is running: `systemctl status otel`.
- Verify the instance's IAM role (`NitroTPM-Cloudwatch`) has `logs:CreateLogStream` and `logs:PutLogEvents` permissions.
- The Docker containers use the `fluentd` logging driver pointing to `localhost:24224`. If OTEL isn't running, container logs will be lost.

