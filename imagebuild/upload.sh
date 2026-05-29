#!/bin/bash
set -xe -o pipefail
source ../.env
TOKEN=$(curl -sX PUT "http://169.254.169.254/latest/api/token" -H "X-aws-ec2-metadata-token-ttl-seconds: 21600")
IDENTITY_DOC=$(curl -sH "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/dynamic/instance-identity/document)
CROSS_ACCOUNT_ID=$(curl -sH "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/tags/instance/cross-account)
AWS_REGION=$(echo "$IDENTITY_DOC" | jq -r .region)

if [[ "$CROSS_ACCOUNT_ID" =~ ^[0-9]+$ ]]; then
  ACCOUNT_ID="$CROSS_ACCOUNT_ID"
else
  ACCOUNT_ID=$(echo "$IDENTITY_DOC" | jq -r .accountId)
fi

echo "Instance Account ID: $ACCOUNT_ID Region: $AWS_REGION"
BUCKET_NAME=${1:-nitrotpm-cross-account-${ACCOUNT_ID}}
AWS_REGION=${2:-us-east-1}
ENCRYPT_KEY=${3:-$ENCRYPT_KEY_ARN}
IMAGES=("code-backend:slim" "vllm:code" "code-frontend")
KEY_FILE="key.file"
echo "Generating data key for encryption"
DATA_KEY_JSON=$(aws kms generate-data-key \
        --key-id "$ENCRYPT_KEY" \
        --key-spec AES_256 \
        --region "$AWS_REGION")
    
PLAINTEXT_KEY=$(echo "$DATA_KEY_JSON" | jq -r '.Plaintext')
echo "$DATA_KEY_JSON" | jq -r '.CiphertextBlob' | base64 --decode > "$KEY_FILE"


    PREFIX_NAME="images"
    TAR_FILE="${PREFIX_NAME}.tar.full"
    ENCRYPTED_FILE="${PREFIX_NAME}.tar.encrypted.full"
    
    
    echo "Saving Docker image: $IMAGE"
    # using zstd improves save time
    echo "Takes about ~5 mins to compress and upload files"
    # SIZE=$(docker image inspect ${IMAGES[1]} --format='{{.Size}}')
    # SIZE=$(docker image inspect ${IMAGES[0]} ${IMAGES[1]} ${IMAGES[2]} --format='{{.Size}}' | awk '{s+=$1} END {print s}')
    START=$(date +%s)

    docker save ${IMAGES[0]} ${IMAGES[1]} ${IMAGES[2]}  | zstd -T0 > $TAR_FILE
    END=$(date +%s)

    # docker save ${IMAGES[0]} ${IMAGES[1]} ${IMAGES[2]} | tqdm --bytes --total $SIZE
    # docker save ${IMAGES[0]}  | zstd -T0 > "$TAR_FILE" 
    echo "Docker save took $((END - START)) seconds"

    
    echo "Encrypting $TAR_FILE with data key"
    echo "$PLAINTEXT_KEY" | base64 --decode > /tmp/datakey.bin
    openssl enc -aes-256-cbc -salt -pbkdf2 -in "$TAR_FILE" -out "$ENCRYPTED_FILE" -pass file:/tmp/datakey.bin
    # Encrypt model_load.config
    openssl enc -aes-256-cbc -salt -pbkdf2 -in "../dockerbuilds/vllm/model_load.config" -out "model_load.config.enc" -pass file:/tmp/datakey.bin
    # rm -f /tmp/datakey.bin
    
    echo "Uploading encrypted files to S3"
    aws s3 cp "$ENCRYPTED_FILE" "s3://$BUCKET_NAME/$ENCRYPTED_FILE" \
        --sse aws:kms --sse --region "$AWS_REGION"
    aws s3 cp "$KEY_FILE" "s3://$BUCKET_NAME/$KEY_FILE" \
        --sse aws:kms --sse  --region "$AWS_REGION"
    aws s3 cp "model_load.config.enc" "s3://$BUCKET_NAME/model_load.config.enc" \
        --sse aws:kms --sse  --region "$AWS_REGION"
    rm -f "$TAR_FILE" "$ENCRYPTED_FILE" "$KEY_FILE"
    echo "Completed: $IMAGE"


echo "All images uploaded successfully"
