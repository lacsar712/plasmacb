// Command plasmacb runs the plasma etch chamber control service.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/lacsar712/plasmacb/internal/app"
	"github.com/lacsar712/plasmacb/internal/config"
)

func main() {
	cfgPath := flag.String("config", "", "optional JSON config path")
	addr := flag.String("addr", "", "listen address override")
	flag.Parse()

	cfg, err := config.LoadJSON(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *addr != "" {
		cfg.ListenAddr = *addr
	}

	application, err := app.New(cfg)
	if err != nil {
		log.Fatalf("app: %v", err)
	}
	defer func() { _ = application.Close() }()

	if err := application.SeedProfiles(time.Now().UTC()); err != nil {
		log.Fatalf("seed: %v", err)
	}
	application.StartPollers()

	handler := application.AttachHTTP()
	fmt.Printf("plasmacb listening on %s chamber=%s\n", cfg.ListenAddr, cfg.ChamberID)
	if err := http.ListenAndServe(cfg.ListenAddr, handler); err != nil {
		log.Fatal(err)
	}
}
