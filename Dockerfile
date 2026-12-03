FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
ARG TARGETARCH
ARG GIT_TAG=
ARG GIT_COMMIT=
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY pkg ./pkg
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -ldflags "-X main.GitTag=${GIT_TAG} -X main.GitCommit=${GIT_COMMIT}" -o /out/skbn cmd/skbn.go

FROM alpine:3.23 AS skbn-backup-tool
ARG TARGETARCH
ARG KUBECTL_VERSION=v1.35.11
ARG KUBECTL_SHA256_amd64=eeddea383a302f9a633a292af1d886054c7cf152fb407f827f12bfe286dc46d6
ARG KUBECTL_SHA256_arm64=e69973a0b8c23412f2f6bba6a91b98579a1787c4d731fb4cb5987ba273763318
RUN apk --no-cache add ca-certificates redis coreutils curl \
    && curl -fsSL --retry 3 -o /usr/bin/kubectl https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${TARGETARCH}/kubectl \
    && eval "KUBECTL_SHA256=\$KUBECTL_SHA256_${TARGETARCH}" \
    && echo "${KUBECTL_SHA256}  /usr/bin/kubectl" | sha256sum -c - \
    && chmod +x /usr/bin/kubectl \
    && addgroup -g 1001 -S skbn \
    && adduser -u 1001 -D -S -G skbn skbn
COPY --from=builder /out/skbn /usr/local/bin/skbn
USER skbn
WORKDIR /home/skbn
CMD ["skbn"]

FROM alpine:3.23
RUN apk --no-cache add ca-certificates
COPY --from=builder /out/skbn /usr/local/bin/skbn
RUN addgroup -g 1001 -S skbn \
    && adduser -u 1001 -D -S -G skbn skbn
USER skbn
WORKDIR /home/skbn
CMD ["skbn"]
