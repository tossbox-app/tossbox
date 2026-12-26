// Command tossbox-server is the optional, self-hosted Tossbox server.
//
//	tossbox-server [-config /etc/tossbox/server.toml]   run
//	tossbox-server invite [-ttl 24h]                    print a one-time invite code
//	tossbox-server check                                validate the configuration
//	tossbox-server version
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tossbox-app/tossbox/internal/server"
)

func main() {
	log.SetFlags(0)
	cfgPath := "/etc/tossbox/server.toml"
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	fl := flag.NewFlagSet(cmd, flag.ExitOnError)
	fl.StringVar(&cfgPath, "config", cfgPath, "arquivo de configuração")
	ttl := fl.Duration("ttl", 24*time.Hour, "validade do convite")
	fl.Parse(args)

	if cmd == "version" {
		fmt.Println("tossbox-server", server.Version)
		return
	}
	cfg, err := server.LoadConfig(cfgPath)
	if err != nil {
		log.Fatalf("tossbox-server: %s: %v", cfgPath, err)
	}
	switch cmd {
	case "check":
		fmt.Printf("ok: modo %s, endereço público %s, TURN %v\n", cfg.Mode, cfg.PublicURL, cfg.TURNSecret != "")
	case "invite":
		code, err := server.NewInvite(cfg.DataDir, *ttl)
		if err != nil {
			log.Fatalf("tossbox-server: %v", err)
		}
		fmt.Printf("%s\n", code)
		fmt.Fprintf(os.Stderr, "Convite válido por %s, para um aparelho só. No Tossbox: Ajustes → Servidor → Código de convite.\n", *ttl)
	case "run":
		s, err := server.New(cfg)
		if err != nil {
			log.Fatalf("tossbox-server: %v", err)
		}
		s.Logf = log.Printf
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := s.Run(ctx); err != nil {
			log.Fatalf("tossbox-server: %v", err)
		}
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %s\n", cmd)
		os.Exit(2)
	}
}
