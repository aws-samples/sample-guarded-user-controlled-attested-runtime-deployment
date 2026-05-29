# Guardian Platform
_Guarded User-controlled Attested Runtime Deployment with Isolated Access NitroTPM_

Secure LLM inference platform using AWS Nitro TPM attestation with Zero Operator Access. This allow models t o be deployed securely in Model Consumers AWS Accounts while protecting model weights. This demo requires two AWS accounts to showcase cross-account access. The accounts do not need to be in the same organization.

This sample code demonstrates the Guardian Platform architecture and is intended for learning and prototyping purposes only and should undergo a thorough security review before any production deployment.

- **Model Builder Account**: Downloads models, encrypts weights, builds container images, uploads artifacts to S3, builds the AMI, and shares it with the Model Consumer Account.
- **Model Consumer Account**: Receives the shared AMI and launches EC2 instances for inference.

## Code Base

```
├── consumer/           # End-user application
│   ├── backend/        # Go API server (TPM attestation, model management)
│   └── frontend/       # React UI
├── controlplane/       # Admin WebSocket server for instance management
│   ├── backend/        # Go WebSocket server
│   └── frontend/       # React terminal UI
├── dockerbuilds/vllm/  # vLLM container with TPM support
└── imagebuild/zoa/     # KIWI-based AL2023 attestable AMI
```

## Prerequisites

- AWS account with appropriate IAM permissions
- Docker & Docker Compose
- Go 1.21+
- Node.js 20+
- NVIDIA GPU (for vLLM inference)
- KIWI NG (for AMI builds)

## Infra Setup

### Model Builder Account (`MODEL_BUILDER_ACCOUNTID`)

This account hosts:
- KMS key for model encryption
- S3 bucket for encrypted model weights
- S3 bucket for container images
- AMI build infrastructure
- CloudWatch log groups for monitoring

### Model Consumer Account (`MODEL_CONSUMER_ACCOUNTID`)

This account hosts:
- EC2 instances running the attestable AMI
- IAM roles for TPM attestation and KMS access

Resources to create:
1. Accept shared AMI from Model Builder Account
2. Create IAM role `NitroTPM-Cloudwatch` for logging
3. Create IAM role for KMS decrypt with TPM attestation policy
4. Launch EC2 instances with Nitro TPM enabled

Note that all scripts are started with `-x` to print all commands for learning purposes.

## Getting Started

### 1. Configure Environment

Copy and configure the `.env` file:

```bash
cd $HOME
cp .env.example .env
```

Required variables in `.env`:
- `ENCRYPT_KEY_ARN` - AWS KMS key ARN for model encryption/decryption (leave blank for now; populate after step 2 using the ModelBuilderStack CloudFormation output)
- `MODEL_BUILDER_ACCOUNTID` - AWS Account ID where models are built and encrypted
- `MODEL_CONSUMER_ACCOUNTID` - AWS Account ID where models are deployed and consumed

### 2. Deploy Cross-Account Infrastructure

From your local machine, deploy the CDK stacks using AWS CLI profiles:

```bash
cd infra
# ~300 seconds
AWS_PROFILE=MY_CONSUMER_AWS_ACCOUNT_ID cdk deploy ModelConsumerStack ModelConsumerVpcStack
# ~800 seconds
AWS_PROFILE=MY_BUILDER_AWS_ACCOUNT_ID cdk deploy ModelBuilderStack ModelBuilderVpcStack
```

---

### Model Builder Account Setup

All remaining steps in this section are performed on the GuardianBuilder instance in the Model Builder Account. Use SSM to log in, clone the repo, and configure the `.env` file (repeat step 1). The `ENCRYPT_KEY_ARN` is found in the CloudFormation output from ModelBuilderStack.

### 3. Download, Encrypt, and Upload the Model Weights

Download a model from Hugging Face, encrypt the weights using KMS envelope encryption, and upload to S3. The encryption is tied to the KMS key's attestation policy only instances that pass TPM attestation with the correct PCR values can decrypt these weights at runtime. To use a different model, replace the model name and `--local-dir` to match.

```bash
cd $(git rev-parse --show-toplevel)
cd dockerbuilds/vllm/
mkdir models
cd models/
# Choose a different model if needed, but also update the --local-dir to match
hf download ibm-granite/granite-4.0-h-1b --local-dir granite-4.0-h-1b --exclude ".*"
# If not found: pip3 install huggingface_hub, or try ~/.local/bin/hf
cd ../
./upload-models.sh
```

### 4. Download AWS Nitro Root Certificate

The backend apps need the Nitro root certificate to verify that PCR values are properly signed. Download it from the [AWS docs](https://docs.aws.amazon.com/enclaves/latest/user/verify-root.html#validation-process) and place it in the build directories:

```bash
cd $(git rev-parse --show-toplevel)
wget https://aws-nitro-enclaves.amazonaws.com/AWS_NitroEnclaves_Root-G1.zip -O /tmp/root.zip && unzip /tmp/root.zip -d /tmp/NitroCert
for dir in consumer/backend/aws_nitro_root.pem controlplane/backend/aws_nitro_root.pem; do cp -v /tmp/NitroCert/root.pem "$dir"; done
```

Copy the nitro-tpm-attest binary into the container image directories so it can run inside the containers:

```bash
cd $(git rev-parse --show-toplevel)
for dir in consumer/backend/nitro-tpm-attest controlplane/backend/nitro-tpm-attest dockerbuilds/vllm/nitro-tpm-attest; do cp -v /usr/bin/nitro-tpm-attest "$dir"; done
```

### 5. Build the Container Images

Build the container images, compress them using zstd, encrypt with KMS, and upload to S3. Container images are stored in S3 rather than a container registry because the AMI pulls and decrypts them at boot using TPM attestation.

```bash
cd $(git rev-parse --show-toplevel)
docker compose build
cd imagebuild/
./upload.sh
```

> [!Note]
> This will take up to 10 minutes.

### 6. Build the AMI

Use KIWI-ng to build the image and upload it as a snapshot using coldsnap, then register it as an AMI. The resulting AMI is immutable — it uses dm-verity for integrity verification and erofs as a read-only filesystem. The build process generates PCR (Platform Configuration Register) measurements that uniquely identify this AMI's boot chain.

```bash
cd $(git rev-parse --show-toplevel)
cd imagebuild/
./build.sh
```

> [!Note]
> This will take up to 15 minutes.

> [!Note]
> If using a different model, edit zoa/root/home/llm/docker-compose.yaml MODEL_NAME env variable.

### 7. Update the KMS Policy with PCR Values

Every AMI build produces unique PCR values. PCR4 measures the boot loader and kernel, while PCR7 captures the Secure Boot state. These values are added to the KMS key policy as conditions, ensuring that only EC2 instances booting this exact AMI can decrypt the model weights and container images.

In the AWS Console, navigate to the KMS key referenced by `ENCRYPT_KEY_ARN`, edit the key policy, and replace `TEMP_KEY_12345678910` with the PCR4 and PCR7 values from the build output:

```bash
cat /mnt/image/pcr_measurements.json
```

### 8. Share the AMI with the Model Consumer Account

```bash
cd $(git rev-parse --show-toplevel)
. ./.env
aws ec2 modify-image-attribute \
  --image-id ami-xxxxxxxxx \
  --launch-permission "Add=[{UserId=$MODEL_CONSUMER_ACCOUNTID}]"
```

### 9. Launch the Control Plane

Still on the GuardianBuilder instance, launch the control plane:

```bash
cd $(git rev-parse --show-toplevel)
cd controlplane/
docker compose up -d
```



---

### Model Consumer Account Setup

Switch to the Model Consumer Account for the remaining steps.

### 10. Configure DNS for the Control Plane

The consumer instances connect back to the control plane via WebSocket for management and monitoring. In the Model Consumer Account's Route 53, create an A record for `controlplane.mymodel.any` pointing to the public IP of the GuardianBuilder instance. See the [Route 53 docs](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/resource-record-sets-values-basic.html).

### 11. Launch the Consumer Instance

Launch an instance on at least a g5.8xlarge. Refer to the ModelConsumerStack CloudFormation stack outputs for security group and subnet values.

```bash
aws ec2 run-instances \
    --image-id "$AMI_ID" \
    --instance-type g5.8xlarge \
    --iam-instance-profile "Arn=arn:aws:iam::$MY_ACCOUNT:instance-profile/Guardian-Consumer" \
    --security-group-ids "$SECURITY_GROUP_ID" \
    --subnet-id "$SUBNET_ID" \
    --metadata-options "InstanceMetadataTags=enabled" \
    --tag-specifications 'ResourceType=instance,Tags=[{Key=Name,Value=ConsumerInstance},{Key=cross-account,Value=MODEL_BUILD_ACCOUNT_ID}]'
```

> [!Note]
> The `cross-account` tag is required, it is the simplest way for the application to resolve cross-account permissions. The subnet should be public for easy access; refer to the CloudFormation stack outputs for valid subnets.

Use EC2 Instance Connect to watch the startup process in real time, or check CloudWatch logs under `/aws/ec2/companyA` in the Model Builder Account. Once the instance finishes booting, it will attest via TPM, decrypt the model weights and container images, and start serving inference. The consumer frontend will be available at `http://ConsumerInstance_IP:3001`.

## Running Locally (Optional)

For development and testing on a Nitro TPM-enabled EC2 instance (not a local laptop — TPM attestation requires Nitro hardware):

```bash
docker compose up --build
```

Services:
- Consumer Frontend: http://ConsumerInstance_IP:3001
- Consumer Backend API: http://ConsumerInstance_IP:8080
- vLLM: http://localhost:8000
- Control Plane Frontend: http://GuardianBuilderInstance_IP:3000
- Control Plane Backend: https://GuardianBuilderInstance_IP:8090

## Key Features

- **TPM-based Attestation**: Secure model decryption using AWS Nitro TPM
- **Zero Operator Access**: Immutable AMI with dm-verity and erofs
- **Secure Model Loading**: KMS integration with attestation documents
- **Real-time Monitoring**: Fluent Bit logs to CloudWatch

## Troubleshooting

See [TROUBLESHOOTING.md](TROUBLESHOOTING.md)


