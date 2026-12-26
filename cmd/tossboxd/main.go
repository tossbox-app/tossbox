// tossboxd is the Tossbox core: it runs in the background, finds nearby
// devices, sends and receives, and serves the local control API used by
// the Tossbox interface.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/tossbox-app/tossbox/internal/config"
	"github.com/tossbox-app/tossbox/internal/control"
	"github.com/tossbox-app/tossbox/internal/core"
)

func main() {
	configDir := flag.String("config-dir", config.DefaultDir(), "pasta de configuração")
	dataDir := flag.String("data-dir", core.DefaultDataDir(), "pasta de dados (histórico)")
	runtimeDir := flag.String("runtime-dir", control.RuntimeDir(), "pasta do soquete de controle")
	version := flag.Bool("version", false, "mostra a versão")
	flag.Parse()
	if *version {
		fmt.Println("tossboxd", core.Version)
		return
	}
	log.SetFlags(log.Ldate | log.Ltime)
	log.SetPrefix("tossboxd: ")

	c, err := core.New(core.Options{ConfigDir: *configDir, DataDir: *dataDir})
	if err != nil {
		log.Fatal(err)
	}
	ctl := &control.Server{Core: c, Dir: *runtimeDir}
	if err := ctl.Listen(); err != nil {
		if errors.Is(err, control.ErrRunning) {
			log.Print(err)
			os.Exit(3)
		}
		log.Fatal(err)
	}
	if err := c.Start(); err != nil {
		// Keep running: the interface shows the error and settings can fix
		// it (e.g. the port is taken by another app).
		log.Print(err)
	}
	st := c.Status()
	log.Printf("%s pronto: %q, porta %d, impressão digital %s…", core.Version, st.Name, st.Port, st.Fingerprint[:12])

	done := make(chan struct{})
	ctl.Quit = func() { close(done) }
	go func() {
		if err := ctl.Serve(); err != nil {
			log.Print(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-sig:
	case <-done:
	}
	ctl.Close()
	c.Close()
}
