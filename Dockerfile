FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY app ./app
COPY tplfunc ./tplfunc
ARG VERSION=0.0-dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags "-X main.version=${VERSION}" -o /out/apisite .

FROM alpine:3.23
LABEL org.opencontainers.image.authors="Aleksei Kovrizhkin <lekovr+apisite@gmail.com>"
# poma dependencies
RUN apk add --no-cache curl make coreutils diffutils gawk git openssl postgresql-client bash
WORKDIR /opt/apisite
COPY --from=builder /out/apisite /usr/bin/apisite
EXPOSE 8080
CMD ["/usr/bin/apisite"]
