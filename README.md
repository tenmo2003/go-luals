# Go Lua Language Server WebSocket Wrapper

A WebSocket wrapper for the Lua Language Server that provides LSP functionality over WebSocket connections.

## Features

- WebSocket-based LSP communication
- Development mode with relaxed CORS policies
- Configurable allowed origins for production
- Health check endpoint
- Docker and Docker Compose support
- Command-line and environment variable configuration

## Usage

### Command Line Options

```bash
./go-lua-ls [options]

Options:
  -dev                    Enable development mode (allows all CORS origins and extra logging)
  -port string           Port to listen on (default: 8080)
  -luals-path string     Path to lua-language-server binary
  -allowed-origins string Comma-separated list of allowed origins for CORS
```

### Environment Variables

- `PORT`: Port to listen on (default: 8080)
- `LUALS_PATH`: Path to lua-language-server binary
- `DEVELOPMENT`: Enable development mode (true/false)
- `ALLOWED_ORIGINS`: Comma-separated list of allowed origins

### Examples

#### Development Mode
```bash
# Enable development mode with extra logging and allow all origins
./go-lua-ls -dev -port 8081

# Or with environment variables
DEVELOPMENT=true PORT=8081 ./go-lua-ls
```

#### Production Mode
```bash
# Production mode with specific allowed origins
./go-lua-ls -port 8080 -allowed-origins "https://myapp.com,https://www.myapp.com"

# Or with environment variables
PORT=8080 ALLOWED_ORIGINS="https://myapp.com,https://www.myapp.com" ./go-lua-ls
```

## Docker Usage

### Build and Run

```bash
# Build the image
docker build -t go-lua-ls .

# Run in production mode
docker run -p 8080:8080 go-lua-ls

# Run in development mode
docker run -p 8080:8080 -e DEVELOPMENT=true go-lua-ls
```

### Docker Compose

```bash
docker-compose up
```

## Endpoints

- `ws://localhost:8080/lsp` - WebSocket endpoint for LSP communication
- `http://localhost:8080/health` - Health check endpoint

## Development

### Local Development

1. Install Go 1.23+
2. Install lua-language-server
3. Run the application:

```bash
go run . -dev -port 8080
```

### Building

```bash
go build -o go-lua-ls .
```

## Configuration

### CORS Origins

In production mode, you must specify allowed origins. In development mode, all origins are allowed.

Default allowed origins: `http://localhost:3000`, `http://localhost:8080`

### Lua Language Server Path

The application looks for lua-language-server in the following order:
1. Command line flag `-luals-path`
2. Environment variable `LUALS_PATH`
3. Default: `/usr/local/bin/lua-language-server`
