#!/bin/bash -e

# Find instance store devices (typically nvme devices that aren't root)
#INSTANCE_STORES=$(lsblk -d -n -o NAME,TYPE | grep disk | awk '{print $1}' | grep nvme | grep -v $(lsblk -n -o NAME,MOUNTPOINT | grep "/$" | awk '{print $1}' | sed 's/[0-9]*$//' | sed 's/p$//' | sed 's|/dev/||'))
INSTANCE_STORES="nvme1n1"
lsblk | grep $INSTANCE_STORES
CHECK_INSTANCE_STORE=$?
S3_EXPRESS_BUCKET=${S3_EXPRESS_BUCKET:-""}
S3_MOUNT_POINT="/mnt/tmp/"

if [ $CHECK_INSTANCE_STORE -eq 0 ]; then
    # Create mount point
    mkdir -p /mnt/instance-store

    # Mount first available instance store
    DEVICE="/dev/$(echo $INSTANCE_STORES | awk '{print $1}')"
    echo "Mounting $DEVICE to /mnt/instance-store"

    # Format if not already formatted
    if ! blkid $DEVICE; then
        mkfs.xfs $DEVICE
    fi

    mount $DEVICE /mnt/instance-store
    echo "Instance store mounted at /mnt/instance-store"
fi
# echo "No instance store devices found, mounting S3 Express"
# if [ -n "$S3_EXPRESS_BUCKET" ]; then
#         mkdir -p "$S3_MOUNT_POINT"
#         mount-s3 --allow-other --allow-delete --file-mode 755 --region us-east-1 s3://$S3_EXPRESS_BUCKET/tmp/ $S3_MOUNT_POINT
#         # mount-s3 "$S3_EXPRESS_BUCKET" "$S3_MOUNT_POINT"
#         echo "S3 Express mounted at $S3_MOUNT_POINT"
# fi
