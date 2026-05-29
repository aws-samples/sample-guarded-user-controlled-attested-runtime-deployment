#!/bin/bash
set -xe -o pipefail
cd "$(dirname "$0")"

sudo rm -rf /mnt/image || true
sudo mkdir -p /mnt/image/

echo "Download Otel contrib release"
curl -L -o zoa/root/home/llm/otel.rpm https://github.com/open-telemetry/opentelemetry-collector-releases/releases/download/v0.146.1/otelcol-contrib_0.146.1_linux_amd64.rpm


time sudo kiwi-ng \
    --debug \
    --color-output \
    --setenv=FALCO_FRONTEND=noninteractive \
    --loglevel 10 \
    --logfile stdout \
    system build \
    --description zoa/ \
    --target-dir /mnt/image
RAW_FILE="secure-zoa-ami.x86_64-1.0.0.raw"

echo "Uploading to EBS snapshot via coldsnap"
SNAPSHOT_ID=$(coldsnap upload "/mnt/image/$RAW_FILE" --wait)

echo "Snapshot ID: $SNAPSHOT_ID"

echo "Checking that snapshot is completed"
aws ec2 wait snapshot-completed --snapshot-ids "$SNAPSHOT_ID" 
# SNAPSHOT_ID="snap-"
echo "Registering AMI"
AMI_ID=$(aws ec2 register-image \
    --name "secure-zoa-ami-$(date +%Y%m%d%H%M%S)" \
    --root-device-name /dev/xvda \
    --block-device-mappings "DeviceName=/dev/xvda,Ebs={SnapshotId=$SNAPSHOT_ID,VolumeType=gp3}" \
    --architecture x86_64 \
    --boot-mode uefi \
    --tpm-support v2.0 \
    --ena-support \
    --query 'ImageId' --output text)
cat /mnt/image/pcr_measurements.json
echo "Updated KMS Policy with new PCR values"
echo "AMI ID: $AMI_ID"