FROM golang:1.23-alpine AS builder
WORKDIR /build
COPY download-s3.go go.mod go.sum ./
RUN GOARCH=amd64 GOOS=linux go build -o download-s3 download-s3.go && chmod +x download-s3.go

FROM nvcr.io/nvidia/vllm:25.12.post1-py3
# RUN apt-get update && \
#     apt-get install -y wget fuse && \
#     wget https://s3.amazonaws.com/mountpoint-s3-release/latest/x86_64/mount-s3.deb && \
#     apt-get install -y ./mount-s3.deb && \
#     rm mount-s3.deb && \
#     apt-get clean && \
#     rm -rf /var/lib/apt/lists/*
RUN apt-get update && apt-get install -y libtss2-esys-3.0.2-0 libtss2-tctildr0 lsof sysstat jq && rm -rf /var/lib/apt/lists/*

# RUN apt-get clean && rm -rf /var/lib/apt/lists/*

RUN groupmod -g 600 tss
RUN useradd -m -u 59 -g tss user
USER user
RUN mkdir -p /home/user/.cache/ && mkdir -p /home/user/.config/
WORKDIR /home/user/
COPY --chmod=755 entrypoint.sh .
COPY --from=builder /build/download-s3 .
COPY model_load.config .
COPY main.py .
COPY nitro-tpm-attest /usr/bin/
# RUN pip install websockets fastapi uvicorn
ENTRYPOINT ["./entrypoint.sh"]
