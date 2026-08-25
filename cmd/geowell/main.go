package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wyw14/cry-130/internal/api"
	"github.com/wyw14/cry-130/internal/service"
)

func main() {
	address := flag.String("addr", "127.0.0.1:21230", "")
	dataDir := flag.String("data", "./data", "")
	flag.Parse()
	runtime, err := service.Open(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := runtime.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: *address, Handler: api.NewRouter(runtime), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := runtime.Shutdown(ctx); err != nil {
			log.Printf("runtime shutdown: %v", err)
		}
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("http shutdown: %v", err)
		}
	}()
	fmt.Printf("GeoWell listening on %s\n", *address)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
