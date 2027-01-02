package console

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/bundles/signalwatch"
	"github.com/leancodebox/GooseForum/app/console/job"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/http/routes"
	"github.com/leancodebox/GooseForum/app/http/views"
	"github.com/leancodebox/GooseForum/app/migration"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/cluster"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/iplocationservice"
	"github.com/leancodebox/GooseForum/app/service/mailservice"
	"github.com/leancodebox/GooseForum/app/service/oauthservice"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
	"github.com/leancodebox/GooseForum/app/service/topicrankservice"
	"github.com/leancodebox/GooseForum/app/shadow"
	"github.com/spf13/cast"
	"github.com/spf13/cobra"
)

// CmdServe represents the available web sub-command.
var CmdServe = &cobra.Command{
	Use:          "serve",
	Short:        "Start web server",
	RunE:         runWeb,
	SilenceUsage: true,
	Args:         cobra.NoArgs,
}

func runWeb(_ *cobra.Command, _ []string) error {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	slog.Info("GooseForum:start")
	slog.Info(fmt.Sprintf("GooseForum:useMem %d KiB", m.Alloc/1024))

	return ginServe()
}

func startDebugServices() {
	if !setting.IsDebug() {
		return
	}
	go servePprof()
}

func servePprof() {
	defer paniclog.Recover("pprof_server")
	// go tool pprof http://localhost:19070/debug/pprof/profile
	// go tool pprof -http=:9001 http://localhost:19070/debug/pprof/heap
	// http://127.0.0.1:19070/debug/pprof/
	const addr = "127.0.0.1:19070"
	srv := &http.Server{
		Addr:              addr,
		Handler:           pprofMux(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("debug listen ", "err", err)
	}
}

func pprofMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}

func ginServe() error {
	port := preferences.GetString("server.port", 8080)
	serverRuntime, err := newServeRuntime(port)
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			return fmt.Errorf("端口 %s 已被占用，请检查是否已有 GooseForum 实例在运行，或修改 server.port", port)
		}
		return err
	}
	preferences.OpenConfigChangeEvent()
	startDebugServices()
	serverRuntime.start()

	slog.Info("GooseForum:listen " + port)
	slog.Info("use port:" + port)
	slog.Info("start use:" + cast.ToString(setting.GetUnitTime()))
	fmt.Println("if in local you can http://localhost:" + port)

	return serverRuntime.wait()
}

type serveRuntime struct {
	server         *http.Server
	startupGate    *middleware.StartupGate
	listener       net.Listener
	quit           chan os.Signal
	failed         chan error
	stopEventPolls chan struct{}
	cancelStartup  context.CancelFunc
	startup        sync.WaitGroup
	shadowDone     <-chan struct{}
}

func newServeRuntime(port string) (*serveRuntime, error) {
	if err := views.ReloadTemplates(); err != nil {
		return nil, fmt.Errorf("load page templates: %w", err)
	}
	engine, err := newGinEngine()
	if err != nil {
		return nil, err
	}
	host := ``
	if setting.IsLocal() {
		host = `127.0.0.1`
	}
	address := fmt.Sprintf("%v:%v", host, port)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", address, err)
	}
	startupGate := middleware.NewStartupGate()
	engine.Use(middleware.SecurityHeader, startupGate.Handler)
	stopEventPolls := make(chan struct{})
	routes.RegisterByGin(engine, stopEventPolls)
	shadow.Local.MountRoutes(engine)
	srv := &http.Server{
		Addr:              address,
		Handler:           engine,
		ReadHeaderTimeout: serverTimeout("server.readHeaderTimeoutSeconds", 10),
		ReadTimeout:       serverTimeout("server.readTimeoutSeconds", 60),
		WriteTimeout:      serverTimeout("server.writeTimeoutSeconds", 60),
		IdleTimeout:       serverTimeout("server.idleTimeoutSeconds", 120),
		MaxHeaderBytes:    1 << 20,
	}
	return &serveRuntime{
		server:         srv,
		stopEventPolls: stopEventPolls,
		startupGate:    startupGate,
		listener:       listener,
		failed:         make(chan error, 1),
		quit:           make(chan os.Signal, 1),
	}, nil
}

func serverTimeout(key string, defaultSeconds int) time.Duration {
	seconds := preferences.GetInt(key, defaultSeconds)
	if seconds < 0 {
		seconds = defaultSeconds
	}
	return time.Duration(seconds) * time.Second
}

func (r *serveRuntime) start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancelStartup = cancel
	cluster.Start(ctx)
	signalwatch.ListenSignal(r.quit)
	go func() {
		defer paniclog.Recover("http_server")
		if err := r.server.Serve(r.listener); !errors.Is(err, http.ErrServerClosed) {
			r.fail(fmt.Errorf("http serve: %w", err))
		}
	}()
	r.startup.Go(func() {
		if err := migration.M(); err != nil {
			r.fail(fmt.Errorf("startup migration failed: %w", err))
			return
		}
		if err := filestorage.Initialize(ctx); err != nil {
			r.fail(fmt.Errorf("initialize file storage: %w", err))
			return
		}
		if err := filestorage.StartBroadcast(ctx); err != nil {
			r.fail(fmt.Errorf("start file storage broadcast: %w", err))
			return
		}
		if err := sitebundle.Initialize(ctx); err != nil {
			r.fail(fmt.Errorf("initialize site themes: %w", err))
			return
		}
		oauthservice.InitSessionStore()
		if err := hotdataserve.StartPageConfigs(ctx); err != nil {
			r.fail(fmt.Errorf("start page configuration: %w", err))
			return
		}
		if ctx.Err() != nil {
			return
		}

		if err := badgeservice.StartDefinitions(ctx); err != nil {
			r.fail(fmt.Errorf("start badge definitions: %w", err))
			return
		}
		if err := hotdataserve.StartForumSnapshots(ctx); err != nil {
			r.fail(fmt.Errorf("start forum snapshots: %w", err))
			return
		}
		iplocationservice.Start(ctx)
		mailservice.StartEmailProcessor()
		topicrankservice.StartWorker()
		job.Run()
		if ctx.Err() == nil {
			r.startupGate.Complete()
			cluster.Ready()
			r.shadowDone = shadow.Local.Start(ctx)
		}
	})
}

func (r *serveRuntime) fail(err error) {
	select {
	case r.failed <- err:
	default:
		slog.Error("additional shutdown error", "err", err)
	}
}

func (r *serveRuntime) wait() error {
	var cause error
	select {
	case sig := <-r.quit:
		slog.Info("Shutdown Server", "signal", sig)
	case cause = <-r.failed:
		slog.Error("Shutdown Server", "err", cause)
	}
	defer signal.Stop(r.quit)
	if r.cancelStartup != nil {
		r.cancelStartup()
		cluster.Drain()
		defer cluster.Stop()
	}
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	close(r.stopEventPolls)
	if err := r.server.Shutdown(shutdownCtx); err != nil {
		slog.Info("Server Shutdown", "err", err)
	}
	r.startup.Wait()
	if !waitForShadow(shutdownCtx, r.shadowDone) {
		slog.Warn("Shadow workers still running at shutdown deadline")
	}
	slog.Info("Server exiting")
	return cause
}

func waitForShadow(ctx context.Context, done <-chan struct{}) bool {
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	case <-ctx.Done():
		// HTTP shutdown may have used the entire deadline after workers exited.
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
}

func newGinEngine() (*gin.Engine, error) {
	var engine *gin.Engine
	if setting.IsDebug() {
		gin.SetMode(gin.DebugMode)
		engine = gin.Default()
	} else {
		gin.DisableConsoleColor()
		gin.SetMode(gin.ReleaseMode)
		engine = gin.New()
	}
	// The local reverse proxy resolves the forwarding chain and overwrites X-Real-IP.
	engine.RemoteIPHeaders = []string{"X-Real-IP"}
	if err := engine.SetTrustedProxies([]string{"127.0.0.0/8", "::1"}); err != nil {
		return nil, fmt.Errorf("configure loopback proxy handling: %w", err)
	}
	return engine, nil
}
