package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os/signal"
	"syscall"

	appconfig "github.com/liambeeton/go-grpc-over-mtls/internal/config"
	"github.com/liambeeton/go-grpc-over-mtls/internal/serverapp"
)

func main() {
	// Load config
	conf, err := appconfig.ParseServer()
	if err != nil {
		log.Fatalf("Failed to load config %v", err)
	}

	// Print config
	fmt.Printf("Host: %s\n", conf.Host)
	fmt.Printf("Port: %d\n", conf.Port)
	fmt.Printf("TLS Enabled: %t\n", conf.TLSEnabled)
	if conf.TLSEnabled {
		fmt.Printf("CA File: %s\n", conf.CaFile)
		fmt.Printf("Key File: %s\n", conf.KeyFile)
		fmt.Printf("Cert File: %s\n", conf.CertFile)
	}

	address := conf.Address()
	lis, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatalf("Failed to start listener %v", err)
	}

	// Close the listener when containing function terminates
	defer func() {
		err = lis.Close()
		if err != nil {
			log.Printf("Failed to close listener %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := serverapp.New(conf)
	if err != nil {
		log.Fatalf("Failed to configure server %v", err)
	}

	// Start the gRPC server
	log.Printf("Server listening at %v", lis.Addr())
	if err := app.Serve(ctx, lis); err != nil {
		log.Fatalf("Failed to serve %v", err)
	}
	log.Printf("Server shut down gracefully")
}
