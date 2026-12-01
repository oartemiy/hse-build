FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/gateway /app/gateway
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/app/gateway"]
