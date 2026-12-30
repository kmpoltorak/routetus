package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kmpoltorak/routetus/internal/bootstrap"
	"github.com/kmpoltorak/routetus/internal/ui"
)

// The variable's name, not a password.
const passwordEnv = "ROUTETUS_UI_PASSWORD"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "routetus-ui:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("routetus-ui", flag.ContinueOnError)
	listen := fs.String("listen", "127.0.0.1:9180", "GUI listener; outside loopback it needs "+passwordEnv+" or, in Docker, --origin and a loopback-published port")
	address := fs.String("api", "http://127.0.0.1:9080", "Management API base URL")
	public := fs.String("origin", "", "Exact numeric loopback browser origin; for a container port published on loopback")
	tokenEnv := fs.String("token-env", "ROUTETUS_MANAGEMENT_TOKEN", "Environment reference for the Management API token")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if !bootstrap.EnvName(*tokenEnv) {
		return fmt.Errorf("invalid token environment reference")
	}
	password := os.Getenv(passwordEnv)
	if *public == "" && password == "" && !bootstrap.Loopback(*listen) {
		return fmt.Errorf("non-loopback binding requires %s, or an explicit loopback --origin and a loopback-published port", passwordEnv)
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	if *public == "" && password == "" {
		*public = "http://" + listener.Addr().String()
	}
	origin, err := url.Parse(*public)
	if *public != "" && (err != nil || origin.Scheme != "http" || !bootstrap.Loopback(origin.Host) || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "") {
		return fmt.Errorf("GUI origin must be an HTTP URL with a numeric loopback address and port")
	}
	handler, err := ui.New(*address, os.Getenv(*tokenEnv), origin.Host, password)
	if err != nil {
		return err
	}
	defer handler.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	fmt.Fprintln(os.Stderr, "Routetus UI listening on", cmp.Or(*public, listener.Addr().String()+", any host, password required"))
	select {
	case err := <-finished:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := server.Shutdown(drain)
		if err != nil {
			_ = server.Close()
		}
		<-finished
		return err
	}
}
