FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/analysis ./cmd/analysis

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/analysis /app/analysis
ENV PORT=8082 DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 8082
ENTRYPOINT ["/app/analysis"]
