// Package donnees est le stockage de l'exemple GraphQL : des projets et leurs
// tâches, dans SQLite, lus et écrits par les requêtes que sqlc génère
// (package db). Il ajoute ce que SQL ne fait pas : la validation, les erreurs
// du domaine, l'ordre attendu par les dataloaders, et la diffusion des tâches
// terminées aux abonnés. Il compte aussi ses requêtes SQL, pour mesurer le
// problème N+1.
package donnees

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	_ "modernc.org/sqlite" // pilote SQLite en Go pur, enregistré sous le nom « sqlite »

	"github.com/laurentpoirierfr/golang-demystified/examples/approfondissements/graphql/internal/db"
)

// ErrIntrouvable signale un projet ou une tâche qui n'existe pas.
var ErrIntrouvable = errors.New("introuvable")

// Store donne accès aux projets et aux tâches.
type Store struct {
	base     *sql.DB
	q        *db.Queries
	requetes atomic.Int64

	mu      sync.Mutex
	abonnes map[chan db.Tache]struct{}
}

// compteur enveloppe la connexion que reçoivent les requêtes générées par
// sqlc (l'interface db.DBTX) et compte chaque requête SQL.
type compteur struct {
	db.DBTX
	n *atomic.Int64
}

func (c compteur) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n.Add(1)
	return c.DBTX.QueryContext(ctx, q, args...)
}

func (c compteur) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n.Add(1)
	return c.DBTX.QueryRowContext(ctx, q, args...)
}

func (c compteur) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	c.n.Add(1)
	return c.DBTX.ExecContext(ctx, q, args...)
}

// Ouvre ouvre une base SQLite (« :memory: » pour une base en mémoire) et crée
// ses tables.
func Ouvre(ctx context.Context, chemin string) (*Store, error) {
	base, err := sql.Open("sqlite", "file:"+chemin+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// Une seule connexion : en mémoire, chaque connexion aurait sa propre base.
	base.SetMaxOpenConns(1)
	if _, err := base.ExecContext(ctx, db.Schema); err != nil {
		base.Close()
		return nil, fmt.Errorf("création des tables : %w", err)
	}
	s := &Store{base: base, abonnes: make(map[chan db.Tache]struct{})}
	s.q = db.New(compteur{base, &s.requetes})
	return s, nil
}

// Exemple renvoie une base en mémoire de nbProjets projets de trois tâches
// chacun, la première faite : toujours les mêmes données, pour des mesures
// reproductibles.
func Exemple(ctx context.Context, nbProjets int) (*Store, error) {
	s, err := Ouvre(ctx, ":memory:")
	if err != nil {
		return nil, err
	}
	for p := 1; p <= nbProjets; p++ {
		projet, err := s.q.CreeProjet(ctx, fmt.Sprintf("Projet %d", p))
		if err != nil {
			return nil, err
		}
		for i := 1; i <= 3; i++ {
			t, err := s.q.CreeTache(ctx, db.CreeTacheParams{ProjetID: projet.ID, Titre: fmt.Sprintf("Tâche %d.%d", p, i)})
			if err != nil {
				return nil, err
			}
			if i == 1 {
				if _, err := s.q.TermineTache(ctx, t.ID); err != nil {
					return nil, err
				}
			}
		}
	}
	s.requetes.Store(0)
	return s, nil
}

// Close ferme la base.
func (s *Store) Close() error { return s.base.Close() }

// Requetes renvoie le nombre de requêtes SQL depuis la dernière remise à
// zéro, et remet le compteur à zéro.
func (s *Store) Requetes() int64 { return s.requetes.Swap(0) }

// Projets renvoie tous les projets.
func (s *Store) Projets(ctx context.Context) ([]db.Projet, error) {
	return s.q.Projets(ctx)
}

// ProjetsParID lit plusieurs projets en une requête, et les renvoie dans
// l'ordre des identifiants, avec une erreur pour chaque absent : c'est le
// contrat d'une fonction de lecture de dataloader. SQL, lui, ne garantit
// aucun ordre pour WHERE id IN (…).
func (s *Store) ProjetsParID(ctx context.Context, ids []int64) ([]db.Projet, []error) {
	lus, err := s.q.ProjetsParID(ctx, ids)
	projets, erreurs := make([]db.Projet, len(ids)), make([]error, len(ids))
	if err != nil {
		for i := range erreurs {
			erreurs[i] = err
		}
		return projets, erreurs
	}
	parID := make(map[int64]db.Projet, len(lus))
	for _, p := range lus {
		parID[p.ID] = p
	}
	for i, id := range ids {
		p, ok := parID[id]
		if !ok {
			erreurs[i] = fmt.Errorf("projet %d : %w", id, ErrIntrouvable)
		}
		projets[i] = p
	}
	return projets, erreurs
}

// TachesDuProjet renvoie les tâches d'un projet.
func (s *Store) TachesDuProjet(ctx context.Context, projetID int64) ([]db.Tache, error) {
	return s.q.TachesDuProjet(ctx, projetID)
}

// TachesDesProjets lit les tâches de plusieurs projets en une requête, et les
// renvoie regroupées par projet, dans l'ordre des identifiants.
func (s *Store) TachesDesProjets(ctx context.Context, projetIDs []int64) ([][]db.Tache, []error) {
	lues, err := s.q.TachesDesProjets(ctx, projetIDs)
	if err != nil {
		return nil, []error{err}
	}
	position := make(map[int64]int, len(projetIDs))
	for i, id := range projetIDs {
		position[id] = i
	}
	resultat := make([][]db.Tache, len(projetIDs))
	for _, t := range lues {
		resultat[position[t.ProjetID]] = append(resultat[position[t.ProjetID]], t)
	}
	return resultat, nil
}

// Tache renvoie une tâche.
func (s *Store) Tache(ctx context.Context, id int64) (db.Tache, error) {
	t, err := s.q.Tache(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, fmt.Errorf("tâche %d : %w", id, ErrIntrouvable)
	}
	return t, err
}

// CreeTache ajoute une tâche à un projet existant.
func (s *Store) CreeTache(ctx context.Context, projetID int64, titre string) (db.Tache, error) {
	titre = strings.TrimSpace(titre)
	if titre == "" {
		return db.Tache{}, errors.New("le titre est obligatoire")
	}
	if _, erreurs := s.ProjetsParID(ctx, []int64{projetID}); erreurs[0] != nil {
		return db.Tache{}, erreurs[0]
	}
	return s.q.CreeTache(ctx, db.CreeTacheParams{ProjetID: projetID, Titre: titre})
}

// TermineTache marque une tâche comme faite, et prévient les abonnés.
func (s *Store) TermineTache(ctx context.Context, id int64) (db.Tache, error) {
	t, err := s.q.TermineTache(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, fmt.Errorf("tâche %d : %w", id, ErrIntrouvable)
	}
	if err != nil {
		return t, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.abonnes {
		select {
		case c <- t:
		default: // un abonné trop lent perd l'événement, sans bloquer les autres
		}
	}
	return t, nil
}

// Abonnes renvoie le nombre d'abonnements en cours.
func (s *Store) Abonnes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.abonnes)
}

// Abonne renvoie un canal qui reçoit chaque tâche terminée, jusqu'à
// l'annulation du contexte.
func (s *Store) Abonne(ctx context.Context) <-chan db.Tache {
	c := make(chan db.Tache, 16)
	s.mu.Lock()
	s.abonnes[c] = struct{}{}
	s.mu.Unlock()
	go func() {
		<-ctx.Done()
		s.mu.Lock()
		delete(s.abonnes, c)
		s.mu.Unlock()
		close(c)
	}()
	return c
}
