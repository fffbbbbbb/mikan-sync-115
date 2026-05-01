package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"

	"mikan-sync-115/api"
	"mikan-sync-115/model"

	"github.com/gin-gonic/gin"
)

//go:embed web/index.html
var webFS embed.FS

func main() {
	port := flag.String("port", "8080", "HTTP server port")
	dbPath := flag.String("db", "data.db", "SQLite database path")
	logPath := flag.String("log", "app.log", "Log file path")
	flag.Parse()

	// Setup structured logging to both stdout and file
	logFile, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatalf("failed to open log file: %v", err)
	}
	defer logFile.Close()

	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	fileHandler := slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug})
	multi := newMultiHandler(handler, fileHandler)
	slog.SetDefault(slog.New(multi))

	slog.Info("starting server", "port", *port, "db", *dbPath, "log", *logPath)

	model.InitDB(*dbPath)
	defer model.DB.Close()

	r := gin.Default()

	// Serve embedded web UI
	webContent, _ := fs.Sub(webFS, "web")
	r.GET("/", func(c *gin.Context) {
		c.FileFromFS("/", http.FS(webContent))
	})
	r.GET("/index.html", func(c *gin.Context) {
		c.FileFromFS("/index.html", http.FS(webContent))
	})

	// API routes
	api.SetupRoutes(r)

	addr := ":" + *port
	if err := r.Run(addr); err != nil {
		slog.Error("server failed to start", "error", err)
		os.Exit(1)
	}
}

// multiHandler fans out log records to multiple handlers.
type multiHandler struct {
	handlers []slog.Handler
}

func newMultiHandler(handlers ...slog.Handler) *multiHandler {
	return &multiHandler{handlers: handlers}
}

func (m *multiHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, h := range m.handlers {
		if err := h.Handle(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hs := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		hs[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: hs}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	hs := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		hs[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: hs}
}
