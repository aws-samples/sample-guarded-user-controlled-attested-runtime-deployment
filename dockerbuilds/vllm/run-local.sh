#!/bin/bash

cd "$(dirname "$0")"

docker build -t vllm:local -f Dockerfile . 

docker run --gpus all -it --rm   --network=host --device /dev/tpm0:/dev/tpm0 --entrypoint=/bin/bash vllm:local 