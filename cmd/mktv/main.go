// Command mktv serves kart.openpak.org, OpenPak's OpenKart site for Mario Kart 8, 8 Deluxe, 7 and Wii.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/openpak/mktv/internal/site"
)

func main() {
	listeners := newHTTPGroup()
	defer listeners.stop()
	cfg, err := site.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("mktv: %v", err)
	}
	h, err := site.New(cfg)
	if err != nil {
		log.Fatalf("mktv: %v", err)
	}
	srv := &http.Server{Addr: cfg.Addr, Handler: h, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("mktv: listening on %s", cfg.Addr)
	listeners.listen(srv)
	listeners.wait()
}
