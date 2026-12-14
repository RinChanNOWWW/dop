package cli

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/dop-engine/dop/internal/server"
	"github.com/spf13/cobra"
)

func newServeCmd(app *App) *cobra.Command {
	var (
		host      string
		port      int
		authToken string
		seedDemo  bool
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the dop Web UI and HTTP API server (exclusively locks the workspace)",
		Long: `Start the local (or remote) HTTP server exposing the ergonomic card-based Web UI and REST/SSE API.

An exclusive OS file lock (<workspace>/serve.lock) ensures that only one 'dop serve' process can serve the same workspace directory at a time.`,
		RunE: func(c *cobra.Command, args []string) error {
			if authToken == "" {
				authToken = os.Getenv("DOP_AUTH_TOKEN")
			}

			deps, err := app.openRuntime()
			if err != nil {
				return err
			}
			defer deps.Close()

			addr := net.JoinHostPort(host, strconv.Itoa(port))

			// Acquire exclusive flock on <workspace>/serve.lock so only one serve process uses this data dir.
			lock, err := deps.ws.AcquireServeLock(addr)
			if err != nil {
				return err
			}
			defer func() { _ = lock.Release() }()

			if seedDemo {
				_ = deps.repo.EnsureDefaultExample()
			}

			srv, err := server.New(deps.ws, deps.repo, deps.store, deps.engine, server.Options{
				Host:      host,
				Port:      port,
				AuthToken: authToken,
			})
			if err != nil {
				return err
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			displayHost := host
			if displayHost == "0.0.0.0" || displayHost == "::" {
				displayHost = "localhost"
			}
			fmt.Fprintf(app.Out, "dop Web UI listening on http://%s:%d\n", displayHost, port)
			fmt.Fprintf(app.Out, "Workspace: %s (lock: %s, pid: %d)\n", deps.ws.Root, deps.ws.LockPath(), os.Getpid())
			if authToken != "" {
				fmt.Fprintln(app.Out, "Auth:      Bearer token enabled")
			}

			return srv.ListenAndServe(ctx, addr)
		},
	}

	cmd.Flags().StringVar(&host, "host", "127.0.0.1", "Host interface to bind (use 0.0.0.0 when deploying on a server)")
	cmd.Flags().IntVarP(&port, "port", "p", 8765, "TCP port to listen on")
	cmd.Flags().StringVar(&authToken, "token", "", "Optional Bearer auth token for remote deployments (or set DOP_AUTH_TOKEN)")
	cmd.Flags().BoolVar(&seedDemo, "seed-example", true, "Create a starter example command if the commands directory is empty")

	return cmd
}
