FROM golang:1.26-alpine AS builder
ARG MINIO_VERSION=RELEASE.2025-09-07T16-13-09Z
RUN GOBIN=/usr/local/bin go install github.com/minio/minio@${MINIO_VERSION}

FROM alpine:latest
RUN apk --no-cache add ca-certificates
COPY --from=builder /usr/local/bin/minio /usr/local/bin/minio
EXPOSE 9000 9001
ENTRYPOINT ["minio"]
