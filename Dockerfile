# syntax=docker/dockerfile:1

# ---- web UI (built once, on the build machine's own architecture)
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---- backend, cross-compiled for the target
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS backend
ARG TARGETOS TARGETARCH TARGETVARIANT
ARG VERSION=dev
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=web /web/dist ./internal/webui/dist
RUN GOARM=${TARGETVARIANT#v} CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/w-vpn .

# ---- Xray-core release for the target, checked against its published digest
FROM --platform=$BUILDPLATFORM alpine:3.22 AS xray
ARG TARGETARCH TARGETVARIANT
ARG XRAY_VERSION=v26.11.9
RUN apk add --no-cache curl unzip
RUN set -eu; \
    case "${TARGETARCH}${TARGETVARIANT}" in \
      amd64) A=64 ;; arm64) A=arm64-v8a ;; armv7) A=arm32-v7a ;; \
      *) echo "unsupported arch ${TARGETARCH}${TARGETVARIANT}"; exit 1 ;; \
    esac; \
    base="https://github.com/XTLS/Xray-core/releases/download/${XRAY_VERSION}/Xray-linux-${A}.zip"; \
    curl -fsSL -o /x.zip "$base"; curl -fsSL -o /x.dgst "$base.dgst"; \
    want=$(grep -i 'SHA2-256' /x.dgst | awk '{print $NF}'); \
    echo "$want  /x.zip" | sha256sum -c -; \
    unzip -o /x.zip xray -d /out; chmod 755 /out/xray

# ---- runtime
FROM alpine:3.22
RUN apk add --no-cache iproute2 ca-certificates tzdata
COPY --from=xray /out/xray /usr/local/bin/xray
COPY --from=backend /out/w-vpn /usr/local/bin/w-vpn
ENV WVPN_DATA=/data WVPN_LISTEN=:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/w-vpn"]
