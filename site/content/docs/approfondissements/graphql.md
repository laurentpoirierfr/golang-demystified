---
title: "V.20 GraphQL"
description: "un schéma GraphQL servi par gqlgen sur des requêtes sqlc, le problème N+1 mesuré et résolu, abonnements et protections."
weight: 200
---

# Chapitre V.20 — GraphQL : gqlgen et sqlc

Avec REST, le serveur décide de la forme des réponses : `/projets/2` renvoie
un projet, `/projets/2/taches` ses tâches, et un écran qui affiche les deux
fait deux appels. Avec [GraphQL](https://graphql.org), le **client** écrit la
forme de la réponse, dans une requête envoyée à une adresse unique :

```graphql
{ projet(id: 2) { nom taches(faites: false) { titre } } }
```

```json
{"data":{"projet":{"nom":"Projet 2","taches":[{"titre":"Tâche 2.2"},{"titre":"Tâche 2.3"}]}}}
```

Ni champ de trop, ni appel de trop. Né chez Facebook en 2012, publié en 2015,
GraphQL est aujourd'hui une spécification de la GraphQL Foundation. Le
serveur publie un **schéma** typé, que les outils lisent : éditeurs avec
complétion, générateurs de clients, documentation.

Ce chapitre construit une API GraphQL de projets et de tâches avec deux
générateurs de code, qui se rejoignent sur les mêmes types Go :

- [sqlc](https://sqlc.dev) génère, depuis des requêtes SQL, des fonctions Go
  typées et les structures de leurs résultats (le chapitre
  [Accès aux données](../sqlc-migrate/) le présente sur PostgreSQL ; ici, sur
  SQLite) ;
- [gqlgen](https://gqlgen.com) génère, depuis le schéma GraphQL, le serveur
  qui exécute les requêtes, et ne laisse à écrire que les **resolvers**.

```
schema.sql + requetes.sql ──sqlc──▶ db.Projet, db.Tache, q.Projets(ctx)…
                                         │
schema.graphqls ──────────gqlgen─────────┴──▶ serveur GraphQL + resolvers à écrire
```

Le code est dans [`examples/approfondissements/graphql`](https://github.com/laurentpoirierfr/golang-demystified/tree/main/examples/approfondissements/graphql) :

```
graphql/
├── schema.graphqls          le schéma GraphQL : le contrat de l'API
├── gqlgen.yml               ce que gqlgen génère, et avec quels types
├── sqlc.yaml                ce que sqlc génère
├── generate.go              go:generate go tool gqlgen generate
├── cmd/serveur/             le serveur, avec l'éditeur GraphiQL
├── graph/
│   ├── generated.go         généré par gqlgen : l'exécution du schéma
│   ├── schema.resolvers.go  les resolvers, écrits à la main
│   ├── chargeurs.go         les dataloaders
│   ├── serveur.go           transports, protections, erreurs
│   └── graph_test.go
└── internal/
    ├── db/                  schema.sql, requetes.sql, et le code généré par sqlc
    ├── donnees/             le stockage : validation, erreurs, abonnés
    └── identifiant/         le type GraphQL ID, en int64
```

## Le schéma

Le schéma est le contrat de l'API, écrit dans le langage de schéma de GraphQL
(SDL). Les chaînes entre `"""` deviennent la documentation :

```graphql
"""
Un projet regroupe des tâches.
"""
type Projet {
  id: ID!
  nom: String!
  taches(faites: Boolean): [Tache!]!
}

type Tache {
  id: ID!
  titre: String!
  faite: Boolean!
  projet: Projet!
}

type Query {
  projets: [Projet!]!
  projet(id: ID!): Projet
  tache(id: ID!): Tache
}

input NouvelleTache {
  projetId: ID!
  titre: String!
}

type Mutation {
  creeTache(entree: NouvelleTache!): Tache!
  termineTache(id: ID!): Tache!
}

type Subscription {
  tacheTerminee(projetId: ID): Tache!
}
```

Trois types d'opérations : les **requêtes** lisent, les **mutations**
écrivent, les **abonnements** reçoivent des événements. Le `!` interdit
`null` : `projet(id:)` peut renvoyer `null` (le projet n'existe pas), mais pas
`nom`. Les relations vont dans les deux sens, `Projet.taches` et
`Tache.projet` : le client navigue dans le graphe aussi loin qu'il veut.

## Du SQL aux types Go : sqlc

Le schéma SQL et les requêtes sont écrits en SQL, et sqlc les vérifie à la
génération : une colonne mal orthographiée est une erreur de génération, pas
une erreur à l'exécution.

```sql
CREATE TABLE projets (
  id  INTEGER PRIMARY KEY,
  nom TEXT    NOT NULL
);

CREATE TABLE taches (
  id        INTEGER PRIMARY KEY,
  projet_id INTEGER NOT NULL REFERENCES projets (id),
  titre     TEXT    NOT NULL,
  faite     BOOLEAN NOT NULL DEFAULT FALSE
);
```

```sql
-- name: Projets :many
SELECT * FROM projets ORDER BY id;

-- name: ProjetsParID :many
SELECT * FROM projets WHERE id IN (sqlc.slice('ids'));

-- name: TachesDesProjets :many
SELECT * FROM taches WHERE projet_id IN (sqlc.slice('projet_ids')) ORDER BY id;

-- name: CreeTache :one
INSERT INTO taches (projet_id, titre) VALUES (?, ?) RETURNING *;
```

`sqlc.slice` accepte une liste : sqlc génère `WHERE id IN (?, ?, …)` avec
autant de paramètres que d'éléments. Ces deux requêtes serviront aux
dataloaders. La configuration désigne le moteur SQLite :

```yaml
version: "2"
sql:
  - engine: "sqlite"
    schema: "internal/db/schema.sql"
    queries: "internal/db/requetes.sql"
    gen:
      go:
        package: "db"
        out: "internal/db"
        emit_empty_slices: true
        rename:
          tach: "Tache"    # sqlc met « taches » au singulier à l'anglaise : Tach
```

sqlc génère les structures et une méthode par requête :

```go
type Tache struct {
	ID       int64
	ProjetID int64
	Titre    string
	Faite    bool
}

func (q *Queries) TachesDesProjets(ctx context.Context, projetIds []int64) ([]Tache, error)
```

> [!WARNING]
> Avec sqlc 1.31, le moteur SQLite décale ses positions après un **caractère
> accentué** dans un commentaire SQL, et rejette les requêtes suivantes
> (`edited query syntax is invalid`). Les fichiers SQL de l'exemple n'ont donc
> pas de commentaires ; les explications sont dans `sqlc.yaml`. Le moteur
> PostgreSQL n'a pas ce défaut.

## Des types SQL aux types GraphQL : gqlgen

gqlgen génère des types Go pour chaque type du schéma, sauf si on lui en
désigne d'existants. Ici, les types GraphQL **sont** les types de sqlc : pas
de structures en double, pas de copie champ à champ entre les couches.

```yaml
models:
  ID:
    model:
      - github.com/…/graphql/internal/identifiant.ID
  Projet:
    model: github.com/…/graphql/internal/db.Projet
  Tache:
    model: github.com/…/graphql/internal/db.Tache
```

gqlgen relie les champs GraphQL aux champs Go par leur nom. Un champ sans
équivalent devient un **resolver** à écrire : `Projet.taches` (aucune colonne)
et `Tache.projet` (la colonne est `projet_id`, pas un projet).

Les identifiants SQL sont des `int64` ; GraphQL écrit un `ID` en chaîne, et
gqlgen ne propose pas cette correspondance. Le package `identifiant` la
définit : gqlgen appelle ses deux fonctions, `MarshalID` et `UnmarshalID`,
pour chaque `ID` du schéma.

```go
func MarshalID(id int64) graphql.Marshaler {
	return graphql.WriterFunc(func(w io.Writer) {
		io.WriteString(w, strconv.Quote(strconv.FormatInt(id, 10)))
	})
}

func UnmarshalID(v any) (int64, error) {
	if s, ok := v.(string); ok {
		return strconv.ParseInt(s, 10, 64) // "3"
	}
	return graphql.UnmarshalInt64(v) // 3
}
```

La génération est lancée par `go generate`, avec gqlgen déclaré comme outil
du module (`go get -tool github.com/99designs/gqlgen`) :

```go
//go:generate go tool gqlgen generate
```

gqlgen écrit les signatures des resolvers dans `schema.resolvers.go`, et
garde le code déjà écrit quand le schéma change.

## Les resolvers

Un resolver reçoit ses arguments déjà décodés et validés d'après le schéma.
Il appelle le stockage, qui appelle les requêtes de sqlc :

```go
func (r *queryResolver) Tache(ctx context.Context, id int64) (*db.Tache, error) {
	t, err := r.Store.Tache(ctx, id)
	if errors.Is(err, donnees.ErrIntrouvable) {
		return nil, nil // le schéma prévoit null
	}
	return &t, err
}

func (r *mutationResolver) CreeTache(ctx context.Context, entree model.NouvelleTache) (*db.Tache, error) {
	t, err := r.Store.CreeTache(ctx, entree.ProjetID, entree.Titre)
	if err != nil {
		return nil, erreur(ctx, err)
	}
	return &t, nil
}
```

Entre les resolvers et sqlc, le package `donnees` ajoute ce que SQL ne fait
pas : la validation du titre, la traduction de `sql.ErrNoRows` en
`ErrIntrouvable`, et la diffusion des tâches terminées aux abonnés.

### Les erreurs

Une réponse GraphQL a deux parties : `data`, et `errors`. Une erreur porte un
message, le chemin du champ en échec, et des **extensions** libres. Le client
teste un code, jamais un message :

```go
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
```

```
mutation { creeTache(entree: {projetId: 99, titre: "x"}) { id } }

{"errors":[{"message":"projet 99 : introuvable","path":["creeTache"],
            "locations":[{"line":1,"column":12}],"extensions":{"code":"INTROUVABLE"}}],
 "data":null}
```

Les fautes contre le schéma sont rejetées avant tout resolver :

```
{ projets { nmo } }

{"errors":[{"message":"Cannot query field \"nmo\" on type \"Projet\". Did you mean \"nom\"?",
            "extensions":{"code":"GRAPHQL_VALIDATION_FAILED"},…}],"data":null}
```

> [!NOTE]
> En GraphQL, une erreur métier répond **200 OK** : le statut HTTP dit que la
> requête a été traitée, `errors` dit ce qui a échoué. La supervision compte
> donc les erreurs dans les réponses, pas les statuts.

## Le problème N+1

La liberté du client a un coût. Cette requête est anodine à écrire :

```graphql
{ projets { nom taches { titre projet { nom } } } }
```

gqlgen appelle un resolver par champ : `projets` une fois, puis `taches`
**pour chaque projet**, puis `projet` **pour chaque tâche**. Sur dix projets
de trois tâches, le stockage compte ses requêtes SQL (une enveloppe autour de
la connexion, l'interface `db.DBTX` que reçoit le code de sqlc) :

| Serveur | Requêtes SQL | Détail |
|---------|-------------:|--------|
| sans dataloaders | **41** | 1 (projets) + 10 (tâches de chaque projet) + 30 (projet de chaque tâche) |
| avec dataloaders | **3** | 1 (projets) + 1 (tâches des dix projets) + 1 (les projets des trente tâches) |

C'est le problème **N+1** : une requête pour la liste, puis une par élément.
Il croît avec les données et avec la profondeur de la requête.

### Les dataloaders

Un **dataloader** regroupe les lectures. gqlgen exécute en parallèle les
resolvers des éléments d'une liste ; chacun demande sa clé au dataloader, qui
attend quelques instants, puis lit **toutes les clés en une requête** :

```go
type Chargeurs struct {
	Projets *dataloadgen.Loader[int64, db.Projet]
	Taches  *dataloadgen.Loader[int64, []db.Tache] // les tâches d'un projet
}

func NouveauxChargeurs(s *donnees.Store) *Chargeurs {
	attente := dataloadgen.WithWait(2 * time.Millisecond)
	return &Chargeurs{
		Projets: dataloadgen.NewLoader(s.ProjetsParID, attente),
		Taches:  dataloadgen.NewLoader(s.TachesDesProjets, attente),
	}
}
```

Le resolver ne voit qu'une clé :

```go
func (r *tacheResolver) Projet(ctx context.Context, obj *db.Tache) (*db.Projet, error) {
	p, err := chargeurs(ctx).Projets.Load(ctx, obj.ProjetID)
	return &p, err
}
```

La fonction de lecture d'un dataloader ([dataloadgen](https://github.com/vikstrous/dataloadgen))
reçoit une liste de clés, et doit renvoyer les valeurs **dans le même ordre**,
avec une erreur par clé absente. SQL, lui, ne garantit aucun ordre pour
`WHERE id IN (…)`. Le stockage fait le lien :

```go
func (s *Store) ProjetsParID(ctx context.Context, ids []int64) ([]db.Projet, []error) {
	lus, err := s.q.ProjetsParID(ctx, ids) // une requête SQL, générée par sqlc
	…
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
```

Les dataloaders gardent en cache ce qu'ils ont lu. Ils sont donc créés **à
chaque requête**, par un middleware, et placés dans son contexte : un cache
partagé entre requêtes servirait des données périmées, ou celles d'un autre
utilisateur.

```go
func AvecChargeurs(s *donnees.Store, suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), cleChargeurs{}, NouveauxChargeurs(s))
		suivant.ServeHTTP(w, r.WithContext(ctx))
	})
}
```

## Les abonnements

Un abonnement est une requête qui reste ouverte : le serveur envoie un
résultat à chaque événement. Le resolver renvoie un **canal**, que gqlgen
lit jusqu'à sa fermeture :

```go
func (r *subscriptionResolver) TacheTerminee(ctx context.Context, projetID *int64) (<-chan *db.Tache, error) {
	evenements := r.Store.Abonne(ctx) // fermé à la fin de l'abonnement
	sortie := make(chan *db.Tache, 1)
	go func() {
		defer close(sortie)
		for t := range evenements {
			if projetID != nil && t.ProjetID != *projetID {
				continue
			}
			select {
			case sortie <- &t:
			case <-ctx.Done():
				return
			}
		}
	}()
	return sortie, nil
}
```

Le contexte est annulé quand le client se déconnecte : la goroutine se
termine, et le stockage oublie l'abonné. Un abonné trop lent perd des
événements plutôt que de bloquer les autres, comme dans le chapitre
[Temps réel](../temps-reel/).

Le serveur accepte deux transports pour les abonnements :
**Server-Sent Events**, du HTTP ordinaire, et **WebSocket** :

```go
srv := handler.New(NewExecutableSchema(config))
srv.AddTransport(transport.SSE{}) // avant POST, qui accepterait aussi la requête
srv.AddTransport(transport.Websocket{KeepAlivePingInterval: 10 * time.Second})
srv.AddTransport(transport.GET{})
srv.AddTransport(transport.POST{})
```

## Protéger le serveur

Une seule requête GraphQL peut demander tout le graphe :
`{ projets { taches { projet { taches { projet { … } } } } } }`. Le serveur
doit refuser ce qui coûte trop **avant** de l'exécuter.

**La complexité.** gqlgen calcule le coût d'une requête depuis le schéma.
Par défaut, chaque champ coûte 1 de plus que ses enfants ; un champ qui
renvoie une liste mérite un multiplicateur :

```go
const coutListe = 10 // on suppose dix éléments

config.Complexity.Query.Projets = func(enfants int) int { return coutListe * enfants }
config.Complexity.Projet.Taches = func(enfants int, _ *bool) int { return coutListe * enfants }
…
srv.Use(extension.FixedComplexityLimit(1000))
```

`{ projets { nom taches { titre } } }` coûte 110. Deux niveaux de plus
coûtent 1 100, et la requête est refusée sans une seule lecture :

```
{"errors":[{"message":"operation has complexity 1100, which exceeds the limit of 1000",
            "extensions":{"code":"COMPLEXITY_LIMIT_EXCEEDED"}}],"data":null}
```

**L'introspection** permet à un client de lire le schéma : GraphiQL en a
besoin pour la complétion. Sur une API publique, elle décrit toute la surface
d'attaque ; l'exemple ne l'active que sur option :

```go
if o.Introspection {
	srv.Use(extension.Introspection{})
}
```

**Les requêtes persistées.** Avec `extension.AutomaticPersistedQuery`, un
client envoie l'empreinte SHA-256 d'une requête déjà connue du serveur au
lieu de son texte : moins d'octets, et des requêtes `GET` que les caches HTTP
gardent. Un cache LRU (`SetQueryCache`) évite aussi d'analyser deux fois la
même requête.

## Les tests

Le package `client` de gqlgen appelle le handler en mémoire, sans réseau, et
décode la réponse dans une structure, **strictement** : un champ demandé
mais absent de la structure fait échouer le test.

```go
func TestNPlusUn(t *testing.T) {
	for _, cas := range []struct {
		nom      string
		options  Options
		requetes int64
	}{
		{"sans dataloaders", Options{SansChargeurs: true}, 41},
		{"avec dataloaders", Options{}, 3},
	} {
		s := exemple(t, 10) // SQLite en mémoire : dix projets de trois tâches
		c := client.New(NouveauServeur(s, cas.options))
		var r struct{ … }
		c.MustPost(`{ projets { nom taches { titre projet { nom } } } }`, &r)
		if n := s.Requetes(); n != cas.requetes {
			t.Errorf("%s : %d requêtes SQL, attendu %d", cas.nom, n, cas.requetes)
		}
	}
}
```

La base SQLite en mémoire (pilote `modernc.org/sqlite`, en Go pur) rend les
tests rapides et sans Docker : le test passe trente fois de suite avec les
mêmes chiffres. L'abonnement est testé de bout en bout, sur un vrai serveur
HTTP, en Server-Sent Events : le test ouvre le flux, attend que l'abonnement
soit enregistré, termine deux tâches de projets différents, et vérifie qu'il
ne reçoit que la bonne.

## Essayer

```bash
cd examples/approfondissements/graphql
go run ./cmd/serveur      # GraphiQL sur http://localhost:8082/
```

GraphiQL complète les requêtes d'après le schéma. En ligne de commande :

```bash
curl -s localhost:8082/query -H 'Content-Type: application/json' \
  -d '{"query":"{ projet(id: 2) { nom taches(faites: false) { titre } } }"}'

# suivre les tâches terminées (Server-Sent Events)
curl -N localhost:8082/query -H 'Accept: text/event-stream' -H 'Content-Type: application/json' \
  -d '{"query":"subscription { tacheTerminee { titre } }"}'

# dans un autre terminal
curl -s localhost:8082/query -H 'Content-Type: application/json' \
  -d '{"query":"mutation { termineTache(id: 2) { titre faite } }"}'
```

Après une modification du schéma GraphQL ou des requêtes SQL :

```bash
make sqlc          # depuis la racine : régénère le code de sqlc
go generate ./...  # régénère le code de gqlgen
```

## REST, gRPC ou GraphQL ?

| Critère | REST + OpenAPI | gRPC / Connect | GraphQL |
|---------|----------------|----------------|---------|
| Qui choisit la forme de la réponse | le serveur | le contrat `.proto` | le client |
| Contrat | OpenAPI | `.proto` | schéma SDL |
| Adresses | une par ressource | une par méthode | une seule |
| Cache HTTP | natif (`GET`) | non | difficile (requêtes persistées) |
| Coût d'une requête | borné par l'opération | borné par la méthode | à limiter (complexité) |
| Temps réel | SSE, WebSocket | flux | abonnements |
| Cas typique | API publique, ressources | entre services | écrans riches, applications mobiles, agrégation |

GraphQL brille quand **plusieurs clients** veulent des vues différentes des
mêmes données : une application mobile qui veut peu de champs, un tableau de
bord qui en veut beaucoup. Il se place souvent devant d'autres services, comme
un BFF : les resolvers appellent des API REST ou gRPC au lieu d'une base.

## En résumé

- Le **schéma** GraphQL est le contrat ; le client choisit les champs, le
  serveur exécute un resolver par champ.
- **sqlc** génère les types et les requêtes depuis le SQL ; **gqlgen** génère
  le serveur depuis le schéma, et peut utiliser directement les types de
  sqlc : une seule définition de `Tache`, du SQL au GraphQL.
- Le problème **N+1** se mesure (41 requêtes SQL) et se résout par des
  **dataloaders** par requête (3), qui s'appuient sur des requêtes
  `IN (sqlc.slice(…))` et rendent les valeurs dans l'ordre des clés.
- Les **abonnements** sont des canaux, servis en SSE ou en WebSocket, et
  libérés par l'annulation du contexte.
- Un serveur public limite la **complexité** des requêtes, coupe
  l'**introspection**, et renvoie des **codes d'erreur** dans les extensions.
