FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/storing ./cmd/storing

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/storing /app/storing
ENV PORT=8081 DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 8081
ENTRYPOINT ["/app/storing"]
