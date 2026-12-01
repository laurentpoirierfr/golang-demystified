package graph

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/99designs/gqlgen/client"

	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/donnees"
)

// exemple renvoie une base en mémoire de nbProjets projets de trois tâches.
func exemple(t *testing.T, nbProjets int) *donnees.Store {
	t.Helper()
	s, err := donnees.Exemple(t.Context(), nbProjets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestRequetes : lectures, et null pour ce qui n'existe pas.
func TestRequetes(t *testing.T) {
	c := client.New(NouveauServeur(exemple(t, 2), Options{}))

	var r struct {
		Projet struct {
			Nom    string
			Taches []struct{ Titre string }
		}
		Absent *struct{ ID string }
	}
	c.MustPost(`{
		projet(id: 2) { nom taches(faites: false) { titre } }
		absent: tache(id: 99) { id }
	}`, &r)

	if r.Projet.Nom != "Projet 2" || len(r.Projet.Taches) != 2 || r.Projet.Taches[0].Titre != "Tâche 2.2" {
		t.Errorf("projet 2 : %+v", r.Projet)
	}
	if r.Absent != nil {
		t.Errorf("une tâche absente devrait valoir null : %+v", r.Absent)
	}
}

// TestMutations : création, et codes d'erreur dans les extensions.
func TestMutations(t *testing.T) {
	c := client.New(NouveauServeur(exemple(t, 1), Options{}))

	var r struct {
		CreeTache struct {
			ID     string
			Titre  string
			Projet struct{ Nom string }
		}
	}
	c.MustPost(`mutation($p: ID!) { creeTache(entree: {projetId: $p, titre: "  Écrire  "}) { id titre projet { nom } } }`,
		&r, client.Var("p", 1))
	if r.CreeTache.ID != "4" || r.CreeTache.Titre != "Écrire" || r.CreeTache.Projet.Nom != "Projet 1" {
		t.Errorf("création : %+v", r.CreeTache)
	}

	for requete, code := range map[string]string{
		`mutation { creeTache(entree: {projetId: 1, titre: " "}) { id } }`: "ENTREE_INVALIDE",
		`mutation { creeTache(entree: {projetId: 9, titre: "x"}) { id } }`: "INTROUVABLE",
		`mutation { termineTache(id: 99) { id } }`:                         "INTROUVABLE",
	} {
		reponse, err := c.RawPost(requete)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(reponse.Errors), `"code":"`+code+`"`) {
			t.Errorf("%s : code %s attendu, erreurs %s", requete, code, reponse.Errors)
		}
	}
}

// requeteImbriquee lit chaque projet, ses tâches, et le projet de chaque
// tâche : le cas d'école du problème N+1.
const requeteImbriquee = `{ projets { nom taches { titre projet { nom } } } }`

// TestNPlusUn compte les requêtes SQL de la requête GraphQL imbriquée, sur
// dix projets de trois tâches, sans puis avec dataloaders.
func TestNPlusUn(t *testing.T) {
	for _, cas := range []struct {
		nom      string
		options  Options
		requetes int64
	}{
		// 1 (projets) + 10 (tâches de chaque projet) + 30 (projet de chaque tâche)
		{"sans dataloaders", Options{SansChargeurs: true}, 41},
		// 1 (projets) + 1 (tâches des 10 projets) + 1 (les 10 projets des tâches)
		{"avec dataloaders", Options{}, 3},
	} {
		s := exemple(t, 10)
		c := client.New(NouveauServeur(s, cas.options))
		var r struct {
			Projets []struct {
				Nom    string
				Taches []struct {
					Titre  string
					Projet struct{ Nom string }
				}
			}
		}
		c.MustPost(requeteImbriquee, &r)
		if len(r.Projets) != 10 || len(r.Projets[9].Taches) != 3 {
			t.Fatalf("%s : réponse incomplète : %+v", cas.nom, r)
		}
		if n := s.Requetes(); n != cas.requetes {
			t.Errorf("%s : %d requêtes SQL, attendu %d", cas.nom, n, cas.requetes)
		}
	}
}

// TestComplexite : une requête trop imbriquée est refusée avant exécution.
func TestComplexite(t *testing.T) {
	s := exemple(t, 10)
	c := client.New(NouveauServeur(s, Options{ComplexiteMax: 1000}))

	var r struct {
		Projets []struct {
			Nom    string
			Taches []struct{ Titre string }
		}
	}
	c.MustPost(`{ projets { nom taches { titre } } }`, &r) // complexité 110

	reponse, err := c.RawPost(`{ projets { taches { projet { taches { titre } } } } }`) // 1100
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reponse.Errors), "COMPLEXITY_LIMIT_EXCEEDED") {
		t.Errorf("la requête aurait dû être refusée : %s", reponse.Errors)
	}
	s.Requetes() // la remise à zéro suit la première requête
	if _, err := c.RawPost(`{ projets { taches { projet { taches { titre } } } } }`); err != nil {
		t.Fatal(err)
	}
	if n := s.Requetes(); n != 0 {
		t.Errorf("une requête refusée ne devrait rien lire : %d requêtes SQL", n)
	}
}

// TestAbonnement suit un abonnement de bout en bout, en Server-Sent Events,
// sur un vrai serveur HTTP.
func TestAbonnement(t *testing.T) {
	s := exemple(t, 2)
	srv := httptest.NewServer(NouveauServeur(s, Options{}))
	defer srv.Close()
	ctx, annule := context.WithTimeout(t.Context(), 5*time.Second)
	defer annule()

	corps := `{"query": "subscription { tacheTerminee(projetId: 2) { titre faite } }"}`
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, strings.NewReader(corps))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	lignes := bufio.NewScanner(rep.Body)
	if !lignes.Scan() || lignes.Text() != ":" { // le serveur ouvre le flux
		t.Fatalf("début du flux inattendu : %q", lignes.Text())
	}
	// Le flux s'ouvre avant que l'abonnement soit enregistré : attendre.
	for s.Abonnes() == 0 {
		if ctx.Err() != nil {
			t.Fatal("abonnement jamais enregistré")
		}
		time.Sleep(time.Millisecond)
	}

	// Deux tâches terminées : celle du projet 1 est filtrée.
	c := client.New(NouveauServeur(s, Options{}))
	var r struct{ TermineTache struct{ ID string } }
	c.MustPost(`mutation { termineTache(id: 2) { id } }`, &r) // tâche 1.2
	c.MustPost(`mutation { termineTache(id: 5) { id } }`, &r) // tâche 2.2

	for lignes.Scan() {
		if donnees, ok := strings.CutPrefix(lignes.Text(), "data: "); ok {
			if donnees != `{"data":{"tacheTerminee":{"titre":"Tâche 2.2","faite":true}}}` {
				t.Errorf("événement inattendu : %s", donnees)
			}
			return
		}
	}
	t.Fatalf("aucun événement reçu : %v", lignes.Err())
}
