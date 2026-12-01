package graph

import (
	"context"
	"net/http"
	"time"

	"github.com/vikstrous/dataloadgen"

	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/db"
	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/donnees"
)

// Chargeurs regroupe les dataloaders d'une requête. Un dataloader attend
// quelques instants les clés demandées par les resolvers qui s'exécutent en
// parallèle, puis les lit toutes en une requête SQL (WHERE id IN (…)) : la
// requête GraphQL { projets { taches { projet } } } coûte trois requêtes SQL au
// lieu de 1 + N + M.
type Chargeurs struct {
	Projets *dataloadgen.Loader[int64, db.Projet]
	Taches  *dataloadgen.Loader[int64, []db.Tache] // les tâches d'un projet
}

// NouveauxChargeurs crée les dataloaders d'une requête. Ils gardent en cache
// ce qu'ils ont lu : un cache par requête, jamais partagé entre utilisateurs.
func NouveauxChargeurs(s *donnees.Store) *Chargeurs {
	attente := dataloadgen.WithWait(2 * time.Millisecond)
	return &Chargeurs{
		Projets: dataloadgen.NewLoader(s.ProjetsParID, attente),
		Taches:  dataloadgen.NewLoader(s.TachesDesProjets, attente),
	}
}

type cleChargeurs struct{}

// AvecChargeurs est un middleware : il crée les dataloaders de chaque requête
// et les place dans son contexte.
func AvecChargeurs(s *donnees.Store, suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), cleChargeurs{}, NouveauxChargeurs(s))
		suivant.ServeHTTP(w, r.WithContext(ctx))
	})
}

// chargeurs renvoie les dataloaders de la requête, ou nil s'il n'y en a pas
// (serveur construit avec SansChargeurs, pour la mesure).
func chargeurs(ctx context.Context) *Chargeurs {
	c, _ := ctx.Value(cleChargeurs{}).(*Chargeurs)
	return c
}
