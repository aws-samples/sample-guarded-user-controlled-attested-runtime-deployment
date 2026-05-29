#!/bin/bash
set -xe -o pipefail
source ../../.env
TOKEN=$(curl -sX PUT "http://169.254.169.254/latest/api/token" -H "X-aws-ec2-metadata-token-ttl-seconds: 21600")
IDENTITY_DOC=$(curl -sH "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/dynamic/instance-identity/document)
CROSS_ACCOUNT_ID=$(curl -sH "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/tags/instance/cross-account)
AWS_REGION=$(echo "$IDENTITY_DOC" | jq -r .region)

if [[ "$CROSS_ACCOUNT_ID" =~ ^[0-9]+$ ]]; then
  ACCOUNT_ID="$CROSS_ACCOUNT_ID"
else
  ACCOUNT_ID=$(echo "$IDENTITY_DOC" | jq -r .accountId)
fi

BUCKET_NAME=${1:-nitrotpm-cross-account-$ACCOUNT_ID}
AWS_REGION=${2:-${AWS_REGION}}
ENCRYPT_KEY=${3:-$ENCRYPT_KEY_ARN}
MODELS_DIR=${4:-./models}
S3_PREFIX="enc_models"

echo "Generating data key for encryption"
DATA_KEY_JSON=$(aws kms generate-data-key \
    --key-id "$ENCRYPT_KEY" \
    --key-spec AES_256 \
    --region "$AWS_REGION")

PLAINTEXT_KEY=$(echo "$DATA_KEY_JSON" | jq -r '.Plaintext')
echo "$DATA_KEY_JSON" | jq -r '.CiphertextBlob' | base64 --decode > "models.key"

echo "$PLAINTEXT_KEY" | base64 --decode > /tmp/datakey.bin

echo "Encrypting and uploading files from $MODELS_DIR"
find "$MODELS_DIR" -type f -not -path "*/.cache/*" | while read -r file; do
    rel_path="${file#$MODELS_DIR/}"
    encrypted_file="/tmp/${rel_path##*/}.encrypted"
    
    openssl enc -aes-256-cbc -salt -pbkdf2 -in "$file" -out "$encrypted_file" -pass file:/tmp/datakey.bin
    
    aws s3 cp "$encrypted_file" "s3://$BUCKET_NAME/$S3_PREFIX/${rel_path}" \
        --sse aws:kms --sse --region "$AWS_REGION"
    
    rm -f "$encrypted_file"
done

    

# rm -f datakey.bin

MODEL_ID=$(ls -1 "$MODELS_DIR" | head -1)
echo "Creating model_load.config $MODELS_DIR : $MODEL_ID"
cat > model_load.config << EOF
{
  "bucket_name": "$BUCKET_NAME",
  "key_path": "$S3_PREFIX/models.key",
  "model_path": "$S3_PREFIX/$MODEL_ID/",
  "region": "$AWS_REGION",
  "model_id": "$MODEL_ID"
}
EOF
file="model_load.config"
rel_path="${file#$MODELS_DIR/}"
encrypted_file="/tmp/${rel_path##*/}.encrypted"
openssl enc -aes-256-cbc -salt -pbkdf2 -in "$file" -out "$encrypted_file" -pass file:/tmp/datakey.bin
aws s3 cp "$encrypted_file" "s3://$BUCKET_NAME/$S3_PREFIX/${rel_path}" \
        --sse aws:kms --sse --region "$AWS_REGION"

echo "Uploading key file to S3"
aws s3 cp "models.key" "s3://$BUCKET_NAME/$S3_PREFIX/models.key" \
    --sse aws:kms --sse --region "$AWS_REGION"

rm -f "models.key"
echo "Models uploaded successfully to s3://$BUCKET_NAME/$S3_PREFIX/"
