FROM golang:1.26.11-alpine AS build

ARG VERSION=dev

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X github.com/JiffyCRM/membership/internal/version.Version=${VERSION}" \
    -o /out/membership ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/membership-migrate ./cmd/migrate

FROM alpine:3.22

RUN addgroup -S -g 65532 membership \
    && adduser -S -u 65532 -G membership membership

COPY --from=build /out/membership /usr/local/bin/membership
COPY --from=build /out/membership-migrate /usr/local/bin/membership-migrate

USER 65532:65532
EXPOSE 50052
ENTRYPOINT ["/usr/local/bin/membership"]
