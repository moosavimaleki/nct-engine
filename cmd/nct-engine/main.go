// Command nct-engine runs the NCT library locally or as an HTTP sidecar.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hamgit.ir/hamed19/nct-go-engine/internal/wire"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: nct-engine replay | serve [-addr 127.0.0.1:8080]")
	}
	switch args[0] {
	case "replay":
		if len(args) != 1 {
			return fmt.Errorf("usage: nct-engine replay < request.json")
		}
		req, s, err := wire.Decode(in)
		if err != nil {
			return err
		}
		buf := bufio.NewWriter(out)
		replayErr := wire.Replay(ctx, buf, req, s)
		return errors.Join(replayErr, buf.Flush())
	case "serve":
		flags := flag.NewFlagSet("serve", flag.ContinueOnError)
		addr := flags.String("addr", "127.0.0.1:8080", "HTTP address")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected serve argument")
		}
		return serve(ctx, *addr)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /v1/replay", func(w http.ResponseWriter, r *http.Request) {
		req, s, err := wire.Decode(http.MaxBytesReader(w, r.Body, 16<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if req.Trace {
			w.Header().Set("Content-Type", "application/x-ndjson")
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		writer := &responseWriter{ResponseWriter: w}
		if err := wire.Replay(r.Context(), writer, req, s); err != nil {
			if writer.written {
				// A trace may already contain valid rows when a later bar fails.
				if req.Trace {
					writeError(writer, 0, err)
				}
			} else {
				writeError(w, http.StatusUnprocessableEntity, err)
			}
		}
	})
	return mux
}

type responseWriter struct {
	http.ResponseWriter
	written bool
}

func (w *responseWriter) Write(p []byte) (int, error) {
	w.written = true
	return w.ResponseWriter.Write(p)
}

func writeError(w http.ResponseWriter, status int, err error) {
	if status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
	}
	if writeErr := json.NewEncoder(w).Encode(map[string]string{"error": err.Error()}); writeErr != nil {
		fmt.Fprintln(os.Stderr, writeErr)
	}
}

func serve(ctx context.Context, addr string) error {
	server := &http.Server{Addr: addr, Handler: handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 30 * time.Second}
	stopped := make(chan error, 1)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := server.Shutdown(shutdown); err != nil {
				stopped <- errors.Join(err, server.Close())
				return
			}
			stopped <- nil
		case <-done:
		}
	}()
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return <-stopped
	}
	return err
}
