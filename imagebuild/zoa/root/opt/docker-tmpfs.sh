#!/bin/bash


echo "Checking if /var/lib/docker is mounted..."
if ! mountpoint -q /var/lib/docker; then 
    echo "Mounting tmpfs to /var/lib/docker (15GB)..."
    mount -t tmpfs -o size=40G,mode=0755 none /var/lib/docker
    echo "Docker tmpfs mount completed."
else
    echo "/var/lib/docker is already mounted."
fi

