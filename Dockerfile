FROM golang:1.25-alpine AS build

WORKDIR /src
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN CGO_ENABLED=0 go build \
    -ldflags="-s -w -X github.com/balyakin/ragimg/internal/buildinfo.Version=${VERSION} -X github.com/balyakin/ragimg/internal/buildinfo.Commit=${COMMIT} -X github.com/balyakin/ragimg/internal/buildinfo.Date=${DATE}" \
    -o /out/ragimg .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 ragimg
USER 10001:10001
WORKDIR /work
COPY --from=build /out/ragimg /usr/local/bin/ragimg
ENTRYPOINT ["ragimg"]
