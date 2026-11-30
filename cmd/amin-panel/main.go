package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/httpapi"
)

func main() {
	addr := os.Getenv("AMIN_PANEL_ADDR")
	if addr == "" { addr = "127.0.0.1:8090" }
	srv := &http.Server{
		Addr: addr,
		Handler: httpapi.New(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	log.Printf("AMIN PANEL native service listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
