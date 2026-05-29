#!/bin/bash
set -e

./download-s3
exec python3 main.py
# exec vllm serve ./model/ --port 8000 --served_model_name $(cat model_load.config | jq -r .model_id)
