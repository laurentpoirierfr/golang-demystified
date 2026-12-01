---
title: "V.19 Documenter une API"
description: "Elements pour lire le contrat d'une API Huma, Spectral pour le vérifier, Prism pour la simuler."
weight: 190
---

# Chapitre V.19 — Documenter une API Huma avec Stoplight

Le chapitre [Une API web complète](../api-web/) écrit la même API de deux
façons. Dans la variante [Huma](https://huma.rocks), le contrat OpenAPI est
**déduit du code** : il ne peut pas mentir. Mais un contrat exact n'est pas
encore un bon contrat. Il doit aussi se **lire** (une documentation qu'un
développeur comprend sans lire le code), se **vérifier** (des règles communes
à toutes les API de l'équipe) et servir **avant que le serveur existe** (une
application web développée en parallèle).

[Stoplight](https://stoplight.io) fournit les outils de ces trois usages,
autour d'OpenAPI :

| Outil | Rôle | Licence |
|-------|------|---------|
| [Elements](https://github.com/stoplightio/elements) | documentation interactive, en composant web | libre (Apache 2.0) |
| [Spectral](https://github.com/stoplightio/spectral) | vérificateur de contrats, à règles configurables | libre (Apache 2.0) |
| [Prism](https://github.com/stoplightio/prism) | serveur simulé, et proxy qui vérifie le vrai serveur | libre (Apache 2.0) |
| Stoplight Platform | éditeur, guides de style, portail de documentation hébergé | commerciale (SmartBear, qui a racheté Stoplight en 2023) |

Huma utilise déjà Elements : c'est sa page `/docs` par défaut. Ce chapitre va
plus loin, sur l'API des tâches du chapitre V.4 :

1. compléter le contrat pour ses lecteurs, depuis le code Go ;
2. servir une page Elements réglée et protégée ;
3. exporter le contrat dans un fichier versionné, que le code ne peut pas
   contredire ;
4. le vérifier avec Spectral, en intégration continue ;
5. simuler l'API avec Prism, et vérifier le vrai serveur à travers lui.

Le code est dans [`examples/approfondissements/api`](https://github.com/laurentpoirierfr/golang-demystified/tree/main/examples/approfondissements/api) :

```
api/
├── .spectral.yaml               les règles de Spectral pour ce contrat
├── openapi-huma.yaml            le contrat exporté (go test … -update)
├── cmd/taches-huma/             le serveur, et l'export du contrat (-contrat)
└── internal/webhuma/
    ├── huma.go                  les opérations (chapitre V.4), et Contrat()
    ├── config.go                ce que le contrat dit à ses lecteurs
    ├── documentation.go         la page Stoplight Elements
    ├── documentation.html
    └── huma_test.go
```

## Ce que Spectral reproche au contrat

Avant de corriger, mesurons. Spectral, avec ses règles standard
(`spectral:oas`), sur le contrat que Huma déduisait au chapitre V.4 :

```
$ spectral lint openapi-huma.yaml
   1:1   warning  oas3-api-servers       OpenAPI "servers" must be present and non-empty array.
  150:6  warning  info-contact           Info object must have "contact" object.                        info
  157:9  warning  operation-description  Operation "description" must be present and non-empty string.  paths./sante.get
 174:11  warning  operation-tag-defined  Operation tags must be defined in global tags.                 paths./sante.get.tags[0]
  …
✖ 14 problems (0 errors, 14 warnings, 0 infos, 0 hints)
```

Quatre défauts, tous du côté du lecteur :

- **aucun serveur** : la documentation ne sait pas quelle adresse appeler ;
- **aucun contact** : personne à qui poser une question ;
- **aucune description d'opération** : seulement des résumés d'une ligne ;
- **des tags non déclarés** : `taches` et `exploitation` regroupent les
  opérations, sans dire ce qu'ils regroupent.

Huma ne peut pas deviner ces informations : c'est au code de les donner.

## Le contrat, écrit pour ses lecteurs

La configuration de Huma est maintenant une fonction, `Config()`, partagée par
le serveur et l'export du contrat. Elle ajoute à la configuration par défaut
ce qui ne sert qu'aux lecteurs :

```go
func Config() huma.Config {
	config := huma.DefaultConfig("API des tâches (Huma)", "1.0.0")
	config.Info.Description = description // en Markdown
	config.Info.Contact = &huma.Contact{
		Name: "Golang Demystified",
		URL:  "https://github.com/laurentpoirierfr/golang-demystified",
	}
	config.Info.License = &huma.License{Name: "MIT", Identifier: "MIT"}
	config.Servers = []*huma.Server{
		{URL: "http://localhost:8081", Description: "Poste de développement (go run ./cmd/taches-huma)"},
	}
	config.Tags = []*huma.Tag{
		{Name: "taches", Description: "Créer, consulter, modifier et supprimer des tâches."},
		{Name: "exploitation", Description: "Ce qu'utilisent l'orchestrateur et la supervision."},
	}
	config.DocsPath = "" // la page /docs est servie par Documentation, et non par Huma
	return config
}
```

Chaque opération gagne une **description**, et la liste des **erreurs**
qu'elle peut renvoyer. Huma ajoute ces réponses au contrat, au format
« problem+json » :

```go
huma.Register(api, huma.Operation{
	OperationID: "detail-tache", Method: http.MethodGet, Path: "/taches/{id}",
	Summary: "Détail d'une tâche", Tags: []string{"taches"},
	Description: "Renvoie une tâche, ou une erreur 404 si elle n'existe pas.",
	Errors:      []int{http.StatusNotFound},
}, …)
```

Les champs des structures se documentent toujours par la balise `doc` :

```go
Statut string `json:"statut" enum:"ok,indisponible" doc:"État du service"`
```

> [!TIP]
> La description de l'API, celles des opérations et des tags acceptent le
> **Markdown** : Elements l'affiche mis en forme. C'est l'endroit pour un
> exemple d'appel, un lien vers un guide, ou la règle d'une erreur métier.

## La page de documentation : Stoplight Elements

[Elements](https://github.com/stoplightio/elements) est un composant web :
une balise `<elements-api>` qui lit un contrat et affiche la documentation,
avec un formulaire **« Try It »** pour appeler l'API depuis le navigateur.

La page que Huma sert par défaut fixe tous les réglages, en anglais. Le
package `webhuma` sert la sienne, calculée une fois au démarrage depuis un
gabarit (`documentation.html`, embarqué par `go:embed`) :

```go
mux.Handle("GET /docs", Documentation(Elements{
	Titre:       "API des tâches",
	Contrat:     "/openapi.yaml",
	Disposition: "sidebar",
}))
```

Chaque champ correspond à un attribut d'Elements :

| Champ | Attribut | Effet |
|-------|----------|-------|
| `Contrat` | `apiDescriptionUrl` | l'adresse du contrat, servi par Huma |
| `Disposition` | `layout` | `sidebar` (menu à gauche) ou `stacked` (une colonne) |
| `Logo` | `logo` | une image en tête du menu |
| `SansEssai` | `hideTryIt` | une documentation publique en lecture seule |
| `SansSchemas` | `hideSchemas` | les schémas restent, mais hors du menu |
| `SansExport` | `hideExport` | pas de bouton de téléchargement du contrat |
| `EssaiAvecCookies` | `tryItCredentialsPolicy` | « Try It » envoie les cookies de session |

Le gabarit n'écrit un attribut que s'il est demandé :

```html
<elements-api
  apiDescriptionUrl="{{.Contrat}}"
  router="hash"
  layout="{{.Disposition}}"
  {{- if .SansEssai}} hideTryIt="true"{{end}}
></elements-api>
```

Elements se charge depuis un CDN. Deux précautions limitent ce qu'un CDN
compromis pourrait faire :

- la **version est fixée**, et chaque fichier porte son **empreinte SRI**
  (`integrity="sha384-…"`) : le navigateur refuse un fichier modifié ;
- une **politique de sécurité** (`Content-Security-Policy`) n'autorise que
  ces deux fichiers, et les appels vers l'API elle-même :

```go
csp := strings.Join([]string{
	"default-src 'none'",
	"connect-src 'self'", // le contrat, et les appels de « Try It »
	"img-src 'self' data:",
	"script-src " + unpkg + "/web-components.min.js",
	"style-src 'unsafe-inline' " + unpkg + "/styles.min.css",
	…
}, "; ")
```

> [!NOTE]
> Pour une documentation **sans CDN**, téléchargez les deux fichiers
> d'Elements, embarquez-les avec `go:embed`, et servez-les depuis l'API : la
> politique de sécurité devient `script-src 'self'`.

## Exporter le contrat

Spectral, Prism et Stoplight Platform lisent un **fichier**, pas un serveur.
La fonction `Contrat()` construit l'API sans la servir, et renvoie son
contrat ; aucun stockage n'est nécessaire, car aucune opération n'est
appelée :

```go
func Contrat() *huma.OpenAPI {
	api := humago.New(http.NewServeMux(), Config())
	Enregistre(api, nil)
	return api.OpenAPI()
}
```

La commande l'écrit à la demande :

```bash
go run ./cmd/taches-huma -contrat > contrat.yaml
```

Le contrat est **versionné**, dans `openapi-huma.yaml`, pour que les outils le
trouvent dans le dépôt, et pour que chaque changement d'API apparaisse dans
les revues de code. Un test garantit qu'il reste celui du code :

```go
var miseAJour = flag.Bool("update", false, "réécrit openapi-huma.yaml d'après le code")

func TestContratExporte(t *testing.T) {
	y, err := Contrat().YAML()
	…
	if *miseAJour {
		os.WriteFile(fichier, y, 0o644)
	}
	versionne, err := os.ReadFile(fichier)
	…
	if !bytes.Equal(versionne, y) {
		t.Errorf("%s n'est plus à jour : go test ./internal/webhuma -update", fichier)
	}
}
```

C'est la technique du **fichier de référence** (*golden file*) : le code
change, le test échoue, et `-update` réécrit le fichier, que la revue de code
examine.

## Vérifier le contrat : Spectral

Les règles standard de Spectral vérifient qu'un contrat est **complet** et
**bien formé**. Une équipe y ajoute les siennes, dans `.spectral.yaml`. Une
règle désigne des parties du contrat par une expression
[JSONPath](https://datatracker.ietf.org/doc/html/rfc9535) (`given`), et leur
applique une fonction (`then`) :

```yaml
extends: ["spectral:oas"]

rules:
  operation-id-kebab-case:
    description: Les operationId sont en kebab-case (cree-tache).
    severity: error
    given: "$.paths[*][*].operationId"
    then:
      function: pattern
      functionOptions:
        match: "^[a-z]+(-[a-z]+)*$"

  erreurs-problem-json:
    description: Les erreurs suivent la RFC 9457 (application/problem+json).
    severity: error
    given: "$.paths[*][*].responses[?(@property.match(/^(4|5|default)/))]"
    then:
      field: "content.application/problem+json"
      function: truthy

  proprietes-documentees:
    description: Chaque propriété d'un schéma porte une description (balise doc de Huma).
    severity: warn
    given: "$.components.schemas[*].properties[*]"
    then:
      field: description
      function: truthy
```

Sur le contrat du chapitre V.4, la troisième règle trouve un quinzième
défaut, que les règles standard laissaient passer :

```
108:16  warning  proprietes-documentees  #/components/schemas/SanteSortieBody/properties/statut n'a pas de description.
```

Après les corrections de ce chapitre, toutes dans le code Go :

```
$ make api-lint
No results with a severity of 'warn' or higher found!
```

`make api-lint` lance Spectral par son image Docker, avec
`--fail-severity warn` : un **avertissement** suffit à échouer. La CI le
lance à chaque modification, après avoir vérifié que le code généré est à
jour :

```yaml
- name: Contrat de l'API Huma (Spectral)
  run: make api-lint
```

Le contrat passe donc deux contrôles : le test prouve qu'il dit **ce que fait
le code**, Spectral qu'il le dit **selon les règles de l'équipe**.

> [!TIP]
> Les règles d'une équipe valent pour toutes ses API : publiez le fichier de
> règles une fois (un dépôt, ou une URL), et chaque projet l'étend
> (`extends: ["https://…/regles.yaml"]`).

## Simuler l'API : Prism

### Un serveur simulé

`prism mock` sert une API **à partir du seul contrat**. L'application web
avance sans attendre le serveur, et ses tests ne dépendent d'aucune base :

```bash
make api-mock          # Prism sur http://localhost:4010
```

```
$ curl localhost:4010/taches
HTTP/1.1 200 OK
[{"$schema":"…/schemas/Tache.json","creation":"2019-08-24T14:15:22Z","faite":true,"id":1,"titre":"Relire le livre"}]
```

Prism **valide la requête** d'après le contrat, puis renvoie l'**exemple** de
la réponse : `"Relire le livre"` vient de la balise `example` du champ Go. Un
en-tête `Prefer` choisit la réponse :

```
$ curl -H 'Prefer: code=404' localhost:4010/taches/1
HTTP/1.1 404 Not Found
{"$schema":"…/schemas/ErrorModel.json","detail":"Property foo is required but is missing.",
 "status":400,"title":"Bad Request",…}
```

Cette réponse montre la limite d'un serveur simulé : il ne dit que **ce que
dit le contrat**. L'exemple d'erreur est celui que Huma donne à son
`ErrorModel`, le même pour toutes les erreurs, d'où ce `"status": 400` dans
une réponse 404. Un client développé contre Prism voit les **formes** des
réponses, pas leur **sens** ; et chaque exemple du contrat compte. Avec
`prism mock -d`, Prism génère des données aléatoires conformes aux schémas,
au lieu des exemples.

### Un proxy qui vérifie le vrai serveur

`prism proxy` se place **devant le vrai serveur**. Il transmet chaque appel,
et vérifie la requête et la réponse d'après le contrat :

```bash
go run ./cmd/taches-huma &
prism proxy openapi-huma.yaml http://localhost:8081 -p 4011
```

```
$ curl -X POST localhost:4011/taches -d '{"titre":"Relire","priorite":1}' -H 'Content-Type: application/json'
HTTP/1.1 422 Unprocessable Entity
sl-violations: [{"location":["request","body"],"severity":"Error","code":"additionalProperties",
                 "message":"Request body must NOT have additional properties; found 'priorite'"}]
{"title":"Unprocessable Entity","status":422,"detail":"validation failed",
 "errors":[{"message":"unexpected property","location":"body.priorite",…}]}
```

Prism signale l'écart dans l'en-tête `sl-violations` et dans son journal ;
Huma, de son côté, a refusé la même requête pour la même raison. Les deux
lectures du contrat concordent. Placé devant un serveur de recette, le proxy
trouve les **réponses** non conformes : un champ renommé, un statut non
documenté, un format de date différent.

## Stoplight Platform

La plateforme hébergée réunit ces outils pour une organisation :

- un **portail de documentation**, construit sur Elements, pour toutes les API
  de l'organisation, avec des pages de guide en Markdown ;
- des **guides de style**, qui sont des règles Spectral partagées ;
- des **serveurs simulés** hébergés, qui sont des Prism ;
- un **éditeur** de contrats, pour l'approche « contrat d'abord ».

Elle se branche sur le **dépôt Git** du projet : elle y lit
`openapi-huma.yaml`, et publie la documentation à chaque modification. C'est
pourquoi le contrat exporté est versionné : avec Huma, le code est la source
du contrat, le dépôt en est la copie, et la plateforme la présente.

> [!NOTE]
> Sans plateforme, une documentation statique suffit souvent : une page HTML
> avec `<elements-api apiDescriptionUrl="openapi-huma.yaml">`, publiée avec le
> contrat sur GitHub Pages.

## Essayer

```bash
cd examples/approfondissements/api
go run ./cmd/taches-huma          # http://localhost:8081/docs

go test ./internal/webhuma -update   # après un changement d'API : réécrit openapi-huma.yaml
make api-lint                        # Spectral, depuis la racine du dépôt
make api-mock                        # Prism, sur http://localhost:4010
```

## En résumé

- Huma déduit un contrat **exact** ; c'est au code de le rendre **lisible** :
  description, contact, serveurs, tags, erreurs, balises `doc` et `example`.
- **Elements** présente le contrat. Servez votre propre page pour la régler,
  avec une version fixée, des empreintes SRI et une politique de sécurité.
- Le contrat **exporté** et **versionné** alimente les outils ; un test de
  fichier de référence l'empêche de diverger du code.
- **Spectral** vérifie le contrat selon les règles de l'équipe, en CI ; un
  avertissement suffit à échouer.
- **Prism** simule l'API d'après le contrat, ou vérifie le vrai serveur ; ses
  réponses ne valent que ce que valent les exemples du contrat.
