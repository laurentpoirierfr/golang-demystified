// Command taches-huma démarre la variante Huma de l'API des tâches.
//
//	go run ./cmd/taches-huma                          # puis http://localhost:8081/docs
//	go run ./cmd/taches-huma -contrat > contrat.yaml  # écrit le contrat OpenAPI et s'arrête
package main

import (
	"cmp"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/api/internal/store"
	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/api/internal/webhuma"
)

func main() {
	contrat := flag.Bool("contrat", false, "écrit le contrat OpenAPI 3.1 (YAML) sur la sortie standard et s'arrête")
	flag.Parse()
	if *contrat {
		y, err := webhuma.Contrat().YAML()
		if err != nil {
			log.Fatal(err)
		}
		os.Stdout.Write(y)
		return
	}

	s, err := store.Ouvre(context.Background(), cmp.Or(os.Getenv("TACHES_BASE"), "file:taches.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("TACHES_ADRESSE"), ":8081"),
		Handler:           webhuma.Routes(s),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("API Huma sur %s, documentation sur /docs", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
