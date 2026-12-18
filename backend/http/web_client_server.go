package http

import (
	"context"
	"errors"
	"fmt"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"net"
	stdhttp "net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/router"
)

// Only the independent public listener is replaced. A change of origins or
// WSS mappings is served from the atomic configuration on the next request.
func StartWebClientServer() error {
	var running *stdhttp.Server
	prepare := func(w config.WebClient) (func(bool), error) {
		if !w.Enabled() {
			return func(commit bool) {
				if commit && running != nil {
					previous := running
					running = nil
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					if previous.Shutdown(ctx) != nil {
						_ = previous.Close()
					}
				}
			}, nil
		}
		server, listener, err := newWebServer(w.Listen)
		if err != nil {
			return nil, err
		}
		return func(commit bool) {
			if !commit {
				_ = listener.Close()
				return
			}
			running = server
			go func() {
				if err := server.Serve(listener); err != nil && !errors.Is(err, stdhttp.ErrServerClosed) && global.Logger != nil {
					global.Logger.Error("web client listener stopped")
				}
			}()
		}, nil
	}
	return service.AllService.SystemSettingService.StartWeb(prepare)
}
func newWebServer(address string) (*stdhttp.Server, net.Listener, error) {
	indexPath := filepath.Join(global.Config.Gin.ResourcesPath, "client", "index.html")
	info, err := os.Lstat(indexPath)
	if err != nil {
		return nil, nil, fmt.Errorf("stat web client index: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("web client index must be a regular file")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, nil, fmt.Errorf("listen for web client: %w", err)
	}
	engine := gin.New()
	engine.Use(gin.Recovery())
	router.WebClientInit(engine)
	engine.NoRoute(func(c *gin.Context) { c.Status(stdhttp.StatusNotFound) })
	server := &stdhttp.Server{
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	return server, listener, nil
}
