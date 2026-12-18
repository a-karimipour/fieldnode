package main

import (
	"context"
	"errors"
	"fieldnode/internal/node"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	sensor := flag.String("sensor", "127.0.0.1:1502", "Modbus TCP address")
	broker := flag.String("broker", "tcp://127.0.0.1:1883", "MQTT URL")
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP address")
	interval := flag.Duration("interval", 2*time.Second, "delay between cycles")
	flag.Parse()
	if *interval <= 0 {
		log.Fatal("interval must be positive")
	}
	n := node.New(*sensor, *broker)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := http.Server{Addr: *addr, Handler: n.Handler(), ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	n.Run(ctx, *interval)
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(shutdown)
}
