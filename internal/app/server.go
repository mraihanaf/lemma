package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/raipod/lemma/internal/features/health"
	"github.com/raipod/lemma/internal/features/todo"
	"github.com/raipod/lemma/internal/platform/httpx"
	"github.com/raipod/lemma/internal/platform/telemetry"
)

const (
	shutdownTimeout = 15 * time.Second
	serviceName     = "lemma-api"
)

// Run loads config, connects infrastructure and serves HTTP until SIGINT/SIGTERM.
func Run(ctx context.Context) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}
	tel, err := telemetry.Setup(ctx, telemetry.Config{
		ServiceName:  serviceName,
		Environment:  cfg.Env,
		Level:        cfg.LogLevel,
		OTLPEndpoint: cfg.OTLPEndpoint,
		Out:          os.Stdout,
	})
	if err != nil {
		return fmt.Errorf("setup telemetry: %w", err)
	}
	log := tel.Logger

	deps, err := NewDeps(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer deps.Close(ctx)

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	handler, err := newHandler(cfg, deps)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	errCh := make(chan error, 1)
	go func() {
		log.InfoContext(ctx, "http server listening", slog.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		log.InfoContext(ctx, "shutting down")
	}

	shutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	srvErr := srv.Shutdown(shutCtx)
	telErr := tel.Shutdown(shutCtx)
	if err := errors.Join(srvErr, telErr); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// DumpOpenAPI writes the OpenAPI 3.1 spec as YAML without touching any infrastructure.
func DumpOpenAPI(w io.Writer) error {
	api, err := specAPI()
	if err != nil {
		return err
	}
	out, err := api.OpenAPI().YAML()
	if err != nil {
		return fmt.Errorf("render openapi: %w", err)
	}
	return write(w, out)
}

// DumpFeatures writes the Markdown feature map without touching any infrastructure.
func DumpFeatures(w io.Writer) error {
	api, err := specAPI()
	if err != nil {
		return err
	}
	return write(w, httpx.FeatureMap(api))
}

func specAPI() (huma.API, error) {
	api := newAPI(chi.NewMux())
	if err := registerAPI(api, services{}, slog.New(slog.DiscardHandler)); err != nil {
		return nil, err
	}
	return api, nil
}

func write(w io.Writer, b []byte) error {
	if _, err := w.Write(b); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func newHandler(cfg Config, d *Deps) (http.Handler, error) {
	r := chi.NewRouter()
	r.Use(
		chimw.RequestID,
		otelhttp.NewMiddleware(serviceName),
		httpx.RequestLogger(d.Log),
		httpx.Recoverer(d.Log),
		chimw.Timeout(cfg.RequestTimeout),
		cors.Handler(cors.Options{
			AllowedOrigins: cfg.CORSOrigins,
			AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions},
			AllowedHeaders: []string{"Content-Type", "Accept"},
		}),
	)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if err := registerAPI(newAPI(r), d.Services, d.Log); err != nil {
		return nil, err
	}
	return r, nil
}

func newAPI(r chi.Router) huma.API {
	cfg := huma.DefaultConfig("lemma API", "1.0.0")
	cfg.CreateHooks = nil
	return humachi.New(r, cfg)
}

func registerAPI(api huma.API, s services, log *slog.Logger) error {
	return errors.Join(
		wrap("health", health.Register(api, s.health, log)),
		wrap("todo", todo.Register(api, s.todo, log)),
	)
}

func wrap(feature string, err error) error {
	if err != nil {
		return fmt.Errorf("register %s: %w", feature, err)
	}
	return nil
}
