package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	stocks "github.com/localitas/localitas-app-stocks"
	"github.com/localitas/localitas-go"
	"github.com/urfave/cli/v3"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	app := &cli.Command{
		Name:    "stocks-server",
		Usage:   "Stocks app server",
		Version: version + " (" + commit + ")",
		Commands: []*cli.Command{
			serveCommand(),
			migrateCommand(),
		},
		DefaultCommand: "serve",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return serveAction(ctx, cmd)
		},
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func commonFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "listen", Value: "127.0.0.1:0", Usage: "listen address (core reaches the app over loopback; a container passes :8000)"},
		&cli.StringFlag{Name: "base-path", Value: "/", Usage: "URL prefix for <base href>"},
	}
}

// newClient is the app's client of core: CORE_URL and LOCALITAS_API_TOKEN
// from its environment, which core sets for every app it starts and
// localitas run for a native run.
func newClient() (*client.Client, error) {
	return client.Default()
}

func serveCommand() *cli.Command {
	return &cli.Command{
		Name:   "serve",
		Usage:  "Start the Stocks server",
		Flags:  commonFlags(),
		Action: serveAction,
	}
}

func serveAction(ctx context.Context, cmd *cli.Command) error {
	basePath := cmd.String("base-path")
	c, err := newClient()
	if err != nil {
		return err
	}
	coreURL, token := c.BaseURL(), c.Token()

	a := stocks.New(c, basePath)

	dbID, err := a.Install(ctx)
	if err != nil {
		return fmt.Errorf("install: %w", err)
	}
	slog.Info("stocks database ready", "db_id", dbID)

	if err := a.InitStore(coreURL, dbID, token); err != nil {
		return fmt.Errorf("init store: %w", err)
	}
	defer a.Store.Close()

	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	mux.HandleFunc("GET /health.json", stocks.HandleHealth)
	mux.HandleFunc("GET /cron.json", stocks.HandleCron)

	ln, err := net.Listen("tcp", cmd.String("listen"))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	fmt.Printf("stocks-server listening on http://localhost:%d\n", addr.Port)

	announcement := c.Announce(ln)

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		slog.Info("shutting down")
		if err := announcement.Withdraw(); err != nil {
			slog.Warn("withdraw from core failed", "error", err)
		}
		os.Exit(0)
	}()

	return http.Serve(ln, mux)
}

func migrateCommand() *cli.Command {
	return &cli.Command{
		Name:  "migrate",
		Usage: "Run database migrations without starting the server",
		Flags: commonFlags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			c, err := newClient()
			if err != nil {
				return err
			}
			a := stocks.New(c, "/")
			dbID, err := a.Install(ctx)
			if err != nil {
				return fmt.Errorf("migrate: %w", err)
			}
			slog.Info("stocks migrations complete", "db_id", dbID)
			return nil
		},
	}
}
