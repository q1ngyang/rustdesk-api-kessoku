//go:build !windows

package http

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	stdhttp "net/http"
	"os/signal"
	"syscall"
	"time"
)

func Run(g *gin.Engine, addr string) {
	server := &stdhttp.Server{
		Addr:              addr,
		Handler:           g,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := server.Shutdown(timeout); err != nil {
			global.Logger.Warnf("public API shutdown: %v", err)
			_ = server.Close()
		}
	case err := <-done:
		if err != nil && err != stdhttp.ErrServerClosed {
			global.Logger.Fatalf("public API server stopped: %v", err)
		}
	}
}
