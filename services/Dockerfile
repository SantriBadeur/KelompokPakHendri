FROM golang:1.23-alpine AS builder

WORKDIR /src
RUN apk add --no-cache git ca-certificates

COPY go.mod ./
COPY shared ./shared
COPY services ./services

ARG SERVICE_NAME
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /out/server ./services/${SERVICE_NAME}

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/server /app/server
EXPOSE 8000 8080
ENTRYPOINT ["/app/server"]
