# syntax=docker/dockerfile:1
FROM golang:1.23-bookworm AS builder

WORKDIR /src

COPY go.mod ./
COPY *.go ./
COPY public ./public

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/admin-ui .

FROM gcr.io/distroless/static-debian12:nonroot

ENV HOST=0.0.0.0 \
    PORT=8080

COPY --from=builder /out/admin-ui /admin-ui

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/admin-ui"]
