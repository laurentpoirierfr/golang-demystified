// Package graph contient le serveur GraphQL : le code généré par gqlgen
// (generated.go), les resolvers et les dataloaders.
package graph

import "github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/donnees"

// Resolver porte les dépendances des resolvers.
type Resolver struct {
	Store *donnees.Store
}
