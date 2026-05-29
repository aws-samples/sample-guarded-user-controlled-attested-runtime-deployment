FROM golang:1.24.11

# Install dependencies
RUN apt-get update && apt-get install -y \
    wget \
    git \
    build-essential \
    libssl-dev \
    curl \
    pkg-config \
    libtss2-sys1t64 \
    libtss2-esys-3.0.2-0t64 \
    libtss2-tctildr0t64 \
    && rm -rf /var/lib/apt/lists/*

RUN groupmod -g 814 tss
RUN useradd -m -g tss user
RUN chmod 1777 /tmp

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o main ./cmd/main.go
COPY nitro-tpm-attest /usr/bin/
USER user

EXPOSE 8000

CMD ["./main"]