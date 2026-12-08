# syntax=docker/dockerfile:1

ARG DEBIAN_IMAGE=debian:bookworm-slim

FROM node:20-bookworm-slim AS web

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm config set registry https://registry.npmmirror.com \
    && npm ci

COPY web/ ./
RUN npm run type-check && npm run build


FROM golang:1.26.6-bookworm AS build

WORKDIR /src

# 与 go.mod 的 go 1.26.4 对齐；local 禁止再去拉 toolchain，避免 proxy.golang.org 中断
ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOPROXY=https://goproxy.cn,direct
ARG BUILD_TAGS=fuse

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web /src/internal/api/web /src/internal/api/web

RUN go build -tags "${BUILD_TAGS}" -trimpath -ldflags="-s -w" -o /out/litepan ./cmd/litepan


FROM ${DEBIAN_IMAGE} AS runtime-base

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata fuse3 \
    && sed -i 's/^#user_allow_other/user_allow_other/' /etc/fuse.conf 2>/dev/null || true \
    && grep -q '^user_allow_other' /etc/fuse.conf || echo user_allow_other >> /etc/fuse.conf \
    && rm -rf /var/lib/apt/lists/*

RUN apt-get update \
    && apt-get install -y --no-install-recommends ffmpeg python3-venv \
    && python3 -m venv /opt/litepan-subtitle \
    && /opt/litepan-subtitle/bin/pip install --no-cache-dir --only-binary=:all: \
        numpy==2.2.6 onnxruntime==1.23.2 pysubs2==1.8.0 charset-normalizer==3.4.4 \
    && /opt/litepan-subtitle/bin/python -c 'import urllib.request; urllib.request.urlretrieve("https://raw.githubusercontent.com/snakers4/silero-vad/be95df9152c0d7618fa1edfeb296fc3dae32376f/src/silero_vad/data/silero_vad_16k_op15.onnx", "/opt/litepan-subtitle/silero.onnx")' \
    && echo '7ed98ddbad84ccac4cd0aeb3099049280713df825c610a8ed34543318f1b2c49  /opt/litepan-subtitle/silero.onnx' | sha256sum -c - \
    && rm -rf /var/lib/apt/lists/*

FROM runtime-base AS runtime

WORKDIR /app

RUN mkdir -p /app/data/log /app/strm /app/mounts

COPY --from=build /out/litepan /app/litepan
COPY scripts/subtitle-align.py /opt/litepan-subtitle/align.py

ENV LITEPAN_DATA_DIR=/app/data \
    LITEPAN_STRM_DIR=/app/strm \
    LITEPAN_LISTEN=:5211 \
    LITEPAN_LOG_LEVEL=info \
    TZ=Asia/Shanghai

EXPOSE 5211 42069/tcp 42069/udp

VOLUME ["/app/data", "/app/strm", "/app/mounts"]

ENTRYPOINT ["/app/litepan"]
