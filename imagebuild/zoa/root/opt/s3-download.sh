#!/bin/bash
set -xe -o pipefail
# We enabled -x for learning purposes disable if not needed
TOKEN=$(curl -sfX PUT "http://169.254.169.254/latest/api/token" -H "X-aws-ec2-metadata-token-ttl-seconds: 21600")
IDENTITY_DOC=$(curl -sfH "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/dynamic/instance-identity/document)
CROSS_ACCOUNT_ID=$(curl -sfH "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/tags/instance/cross-account)
AWS_REGION=$(echo "$IDENTITY_DOC" | jq -r .region)

if [[ "$CROSS_ACCOUNT_ID" =~ ^[0-9]+$ ]]; then
  ACCOUNT_ID="$CROSS_ACCOUNT_ID"
else
  ACCOUNT_ID=$(echo "$IDENTITY_DOC" | jq -r .accountId)
fi

echo "Instance Account ID: $ACCOUNT_ID Region: $AWS_REGION"
BUCKET_NAME=${1:-nitrotpm-cross-account-${ACCOUNT_ID}}
# AWS_REGION=${2:-${AWS_REGION}}
PREFIX_NAME="images"
KEY_FILE="key.file"
ENCRYPTED_FILE="${PREFIX_NAME}.tar.encrypted.full"
TAR_FILE="${PREFIX_NAME}.tar.full"

delete_file(){
  local msg="${1:-ERR - Deleting all downloaded files}"
  echo "$msg"
  cd /tmp/
  rm -f "$ENCRYPTED_FILE" "$KEY_FILE" "$TAR_FILE" /tmp/datakey.bin /tmp/private.key || true
}

trap 'delete_file "ERROR - Delete all downloaded files"' ERR
cd /tmp/

echo "Downloading encrypted files from S3"
# set this value to 1 if downloading to s3 mount point for better compatability
# aws configure set default.s3.max_concurrent_requests 10
aws s3 cp "s3://$BUCKET_NAME/$KEY_FILE" "$KEY_FILE" --region "$AWS_REGION"

echo "Generating RSA key pair for attestation"
private_key="$(openssl genrsa 2>/dev/null | base64 --wrap 0)"
public_key="$(openssl rsa -pubout -in <(base64 --decode <<< "$private_key") -outform DER 2>/dev/null | base64 --wrap 0)"

echo "Requesting attestation document"
attestation_doc="$(nitro-tpm-attest --public-key <(base64 --decode <<< "$public_key") | base64 --wrap 0)"

echo "Decrypting data key with KMS using attestation"
plaintext_cms=$(aws kms decrypt \
    --region "$AWS_REGION" \
    --ciphertext-blob "fileb://$KEY_FILE" \
    --recipient "KeyEncryptionAlgorithm=RSAES_OAEP_SHA_256,AttestationDocument=$attestation_doc" \
    --output text \
    --query CiphertextForRecipient)

PLAINTEXT_KEY=$(base64 --decode <<< "$plaintext_cms" | openssl cms -decrypt -inform DER -inkey <(base64 --decode <<< "$private_key") | base64 --wrap 0)
echo "$PLAINTEXT_KEY" | base64 --decode > /tmp/datakey.bin

echo "Load File to docker immediately"
aws s3 cp "s3://$BUCKET_NAME/$ENCRYPTED_FILE" - --region "$AWS_REGION" | \
    openssl enc -aes-256-cbc -d -salt -pbkdf2 -pass file:/tmp/datakey.bin | \
    docker load

rm -f /tmp/datakey.bin /tmp/$ENCRYPTED_FILE
delete_file "Deleting temporary files"
echo "Images loaded successfully"
