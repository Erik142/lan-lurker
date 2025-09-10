package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Erik142/netmon/internal/netmon"
	"github.com/Erik142/netmon/internal/web"
	"github.com/sirupsen/logrus"
)

func init() {
	logrus.SetFormatter(&logrus.JSONFormatter{})
	logrus.SetLevel(logrus.InfoLevel)
}

func main() {
	if os.Geteuid() != 0 {
		logrus.Fatal("This application requires root privileges to run.")
	}

	// Create a context that is cancelled on a SIGINT or SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Create and run the SSE broker
	sseBroker := web.NewSSEBroker()
	go sseBroker.Run()

	scanSubnets := os.Getenv("SCAN_SUBNET")
	if scanSubnets == "" {
		logrus.Fatal("SCAN_SUBNET environment variable not set. Please provide a comma-separated list of subnets to scan.")
	}
	subnets := strings.Split(scanSubnets, ",")

	monitor, err := netmon.NewMonitor(subnets, sseBroker)
	if err != nil {
		logrus.Fatalf("Error creating monitor: %v", err)
	}

	// Setup HTTP server
	mux := http.NewServeMux()
	fs := http.FileServer(http.Dir("./frontend/build"))
	mux.Handle("/", fs)
	mux.HandleFunc("/api/events", sseBroker.HTTPHandler)

	server := &http.Server{Addr: ":8080", Handler: mux}

	go func() {
		logrus.Println("Starting web server on :8080...")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logrus.Fatalf("Error starting web server: %v", err)
		}
	}()

	logrus.Println("Starting LAN-Lurker...")
	go monitor.Run(ctx)

	// Wait for the context to be cancelled
	<-ctx.Done()

	// Stop the monitor and shutdown the server
	logrus.Println("Shutting down...")

	// Create a new context for shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logrus.Fatalf("Server shutdown failed: %v", err)
	}
}