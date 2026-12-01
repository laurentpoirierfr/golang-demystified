package graph

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/donnees"
)

// Options règle le serveur GraphQL.
type Options struct {
	// ComplexiteMax refuse les requêtes trop coûteuses (0 : pas de limite).
	ComplexiteMax int
	// Introspection permet aux outils (GraphiQL, générateurs de clients) de
	// lire le schéma. À couper sur une API publique.
	Introspection bool
	// SansChargeurs désactive les dataloaders : pour mesurer le problème N+1.
	SansChargeurs bool
}

// coutListe est le coût attribué à un champ qui renvoie une liste : on
// suppose dix éléments, chacun coûtant ce que coûtent ses champs.
const coutListe = 10

// NouveauServeur renvoie le handler HTTP de l'API GraphQL.
func NouveauServeur(s *donnees.Store, o Options) http.Handler {
	config := Config{Resolvers: &Resolver{Store: s}}
	config.Complexity.Query.Projets = func(enfants int) int { return coutListe * enfants }
	config.Complexity.Projet.Taches = func(enfants int, _ *bool) int { return coutListe * enfants }

	srv := handler.New(NewExecutableSchema(config))
	// Abonnements : Server-Sent Events, puis WebSocket. SSE doit précéder POST,
	// qui accepterait aussi la requête.
	srv.AddTransport(transport.SSE{})
	srv.AddTransport(transport.Websocket{KeepAlivePingInterval: 10 * time.Second})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})

	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000)) // requêtes déjà analysées
	srv.Use(extension.AutomaticPersistedQuery{Cache: lru.New[string](100)})
	if o.Introspection {
		srv.Use(extension.Introspection{})
	}
	if o.ComplexiteMax > 0 {
		srv.Use(extension.FixedComplexityLimit(o.ComplexiteMax))
	}

	if o.SansChargeurs {
		return srv
	}
	return AvecChargeurs(s, srv)
}

// erreur traduit une erreur du domaine en erreur GraphQL, avec un code dans
// ses extensions : le client teste le code, pas le message.
func erreur(ctx context.Context, err error) error {
	code := "ENTREE_INVALIDE"
	if errors.Is(err, donnees.ErrIntrouvable) {
		code = "INTROUVABLE"
	}
	return &gqlerror.Error{
		Path:       graphql.GetPath(ctx),
		Message:    err.Error(),
		Extensions: map[string]any{"code": code},
	}
}
