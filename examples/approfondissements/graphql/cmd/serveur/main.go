// Command serveur démarre l'API GraphQL de l'exemple, sur une base SQLite en
// mémoire remplie de données de démonstration, avec l'éditeur GraphiQL.
//
//	go run ./cmd/serveur     # puis http://localhost:8082/
package main

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/99designs/gqlgen/graphql/playground"

	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/graph"
	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/donnees"
)

func main() {
	s, err := donnees.Exemple(context.Background(), 10)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	mux := http.NewServeMux()
	mux.Handle("/query", graph.NouveauServeur(s, graph.Options{
		ComplexiteMax: 1000,
		Introspection: true, // GraphiQL lit le schéma par introspection
	}))
	mux.Handle("GET /{$}", playground.Handler("Projets et tâches", "/query"))

	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("GRAPHQL_ADRESSE"), ":8082"),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("API GraphQL sur %s/query, GraphiQL sur %s/", srv.Addr, srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
