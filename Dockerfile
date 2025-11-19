FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache curl unzip && \
    curl -L -O --output-dir /tmp https://github.com/LuaLS/lua-language-server/releases/download/3.15.0/lua-language-server-3.15.0-linux-x64.tar.gz && \
    mkdir -p /lua-language-server && \
    tar -xzf /tmp/lua-language-server-3.15.0-linux-x64.tar.gz -C /lua-language-server && \
    rm /tmp/lua-language-server-3.15.0-linux-x64.tar.gz

COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o go-lua-ls .

# use Debian slim for glibc compatibility
FROM debian:bookworm-slim

RUN rm -rf /var/lib/apt/lists/*

COPY --from=builder /lua-language-server /lua-language-server
COPY --from=builder /app/go-lua-ls /go-lua-ls

ENV PORT=8080
ENV LUALS_PATH=/lua-language-server/bin/lua-language-server
ENV DEVELOPMENT=false
ENV ALLOWED_ORIGINS=http://localhost:3000,http://localhost:8080

ENTRYPOINT ["/go-lua-ls"]
