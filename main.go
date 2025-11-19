package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

type LSPMessage struct {
	JSONRPCVersion string `json:"jsonrpc"`
	ID             any    `json:"id,omitempty"`
	Method         string `json:"method,omitempty"`
	Params         any    `json:"params,omitempty"`
	Result         any    `json:"result,omitempty"`
	Error          any    `json:"error,omitempty"`
}

type Config struct {
	Development    bool
	Port           string
	LualsPath      string
	AllowedOrigins []string
}

type LuaLSWrapper struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser
	mu     sync.Mutex
}

func NewLuaLSWrapper(lualsPath string) (*LuaLSWrapper, error) {
	cmd := exec.Command(lualsPath)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start lua-language-server: %w", err)
	}

	wrapper := &LuaLSWrapper{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		stderr: stderr,
	}

	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			log.Printf("[luals stderr] %s", scanner.Text())
		}
	}()

	return wrapper, nil
}

func (w *LuaLSWrapper) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.stdin != nil {
		w.stdin.Close()
	}
	if w.cmd != nil && w.cmd.Process != nil {
		w.cmd.Process.Kill()
		w.cmd.Wait()
	}
	return nil
}

func (w *LuaLSWrapper) WriteMessage(msg []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(msg))
	if _, err := w.stdin.Write([]byte(header)); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}
	if _, err := w.stdin.Write(msg); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}
	return nil
}

func (w *LuaLSWrapper) ReadMessage() ([]byte, error) {
	reader := bufio.NewReader(w.stdout)

	var contentLength int
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("failed to read header: %w", err)
		}

		if line == "\r\n" {
			break
		}

		var length int
		if n, _ := fmt.Sscanf(line, "Content-Length: %d", &length); n == 1 {
			contentLength = length
		}
	}

	if contentLength == 0 {
		return nil, fmt.Errorf("no content-length header found")
	}

	body := make([]byte, contentLength)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	return body, nil
}

func createUpgrader(config *Config) websocket.Upgrader {
	return websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			if config.Development {
				log.Printf("Development mode: allowing all origins")
				return true
			}

			origin := r.Header.Get("Origin")
			if origin == "" {
				log.Printf("No origin header, rejecting connection")
				return false
			}

			if slices.Contains(config.AllowedOrigins, origin) {
				log.Printf("Origin %s is allowed", origin)
				return true
			}

			log.Printf("Origin %s is not allowed", origin)
			return false
		},
	}
}

func handleWebSocket(config *Config) http.HandlerFunc {
	upgrader := createUpgrader(config)

	return func(w http.ResponseWriter, r *http.Request) {

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("Failed to upgrade connection: %v", err)
			return
		}
		defer conn.Close()

		log.Printf("New WebSocket connection from %s", conn.RemoteAddr())
		if config.Development {
			log.Printf("Development mode: extra logging enabled")
		}

		wrapper, err := NewLuaLSWrapper(config.LualsPath)
		if err != nil {
			log.Printf("Failed to start lua-language-server: %v", err)
			conn.WriteJSON(map[string]string{"error": err.Error()})
			return
		}
		defer wrapper.Close()

		done := make(chan struct{})

		go func() {
			defer close(done)
			for {
				msg, err := wrapper.ReadMessage()
				if err != nil {
					log.Printf("Error reading from luals: %v", err)
					return
				}

				if config.Development {
					log.Printf("Sending to client: %s", string(msg))
				}

				if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					log.Printf("Error writing to WebSocket: %v", err)
					return
				}
			}
		}()

		for {
			select {
			case <-done:
				return
			default:
				_, message, err := conn.ReadMessage()
				if err != nil {
					log.Printf("Error reading from WebSocket: %v", err)
					return
				}

				if config.Development {
					log.Printf("Received from client: %s", string(message))
				}

				var lspMsg LSPMessage
				if err := json.Unmarshal(message, &lspMsg); err != nil {
					log.Printf("Invalid JSON-RPC message: %v", err)
					continue
				}

				if err := wrapper.WriteMessage(message); err != nil {
					log.Printf("Error writing to luals: %v", err)
					return
				}
			}
		}
	}
}

func parseConfig() *Config {
	var (
		development = flag.Bool("dev", false, "Enable development mode (allows all CORS origins and extra logging)")
		port        = flag.String("port", "", "Port to listen on (default: 8080)")
		lualsPath   = flag.String("luals-path", "", "Path to lua-language-server binary")
		origins     = flag.String("allowed-origins", "", "Comma-separated list of allowed origins for CORS")
	)
	flag.Parse()

	config := &Config{
		Development: *development,
	}

	if *port != "" {
		config.Port = *port
	} else if envPort := os.Getenv("PORT"); envPort != "" {
		config.Port = envPort
	} else {
		config.Port = "8080"
	}

	if *lualsPath != "" {
		config.LualsPath = *lualsPath
	} else if envPath := os.Getenv("LUALS_PATH"); envPath != "" {
		config.LualsPath = envPath
	} else {
		commonPaths := []string{
			"/home/tenmo/.local/share/nvim/mason/packages/lua-language-server/libexec/bin/lua-language-server",
			"/home/tenmo/.local/share/nvim/mason/bin/lua-language-server",
			"/usr/local/bin/lua-language-server",
			"/usr/bin/lua-language-server",
			"lua-language-server", // Try PATH
		}

		config.LualsPath = ""
		for _, path := range commonPaths {
			if _, err := os.Stat(path); err == nil {
				config.LualsPath = path
				break
			}
		}

		if config.LualsPath == "" {
			config.LualsPath = "/home/tenmo/.local/share/nvim/mason/packages/lua-language-server/libexec/bin/lua-language-server"
		}
	}

	if *origins != "" {
		config.AllowedOrigins = strings.Split(*origins, ",")
		for i, origin := range config.AllowedOrigins {
			config.AllowedOrigins[i] = strings.TrimSpace(origin)
		}
	} else if envOrigins := os.Getenv("ALLOWED_ORIGINS"); envOrigins != "" {
		config.AllowedOrigins = strings.Split(envOrigins, ",")
		for i, origin := range config.AllowedOrigins {
			config.AllowedOrigins[i] = strings.TrimSpace(origin)
		}
	} else {
		config.AllowedOrigins = []string{"http://localhost:3000", "http://localhost:8080"}
	}

	if envDev := os.Getenv("DEVELOPMENT"); envDev != "" {
		if dev, err := strconv.ParseBool(envDev); err == nil {
			config.Development = dev
		}
	}

	return config
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "healthy",
		"service": "go-lua-ls",
	})
}

func main() {
	config := parseConfig()

	http.HandleFunc("/lsp", handleWebSocket(config))
	http.HandleFunc("/health", healthCheck)

	log.Printf("Starting Lua Language Server WebSocket wrapper on port %s", config.Port)
	log.Printf("WebSocket endpoint: ws://localhost:%s/lsp", config.Port)
	log.Printf("Health check endpoint: http://localhost:%s/health", config.Port)
	log.Printf("Development mode: %v", config.Development)
	log.Printf("Lua LS path: %s", config.LualsPath)

	if !config.Development {
		log.Printf("Allowed origins: %v", config.AllowedOrigins)
	}

	if err := http.ListenAndServe(":"+config.Port, nil); err != nil {
		log.Fatal("ListenAndServe:", err)
	}
}
