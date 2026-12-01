package webhuma

import "github.com/danielgtaylor/huma/v2"

// description présente l'API en tête de la documentation. Stoplight Elements
// l'affiche en Markdown.
const description = `La même API que celle générée par oapi-codegen, écrite avec Huma : le contrat
est déduit des types Go des entrées et des sorties de chaque opération.

Les erreurs suivent la [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)
(` + "`application/problem+json`" + `) : un statut, un titre, un détail, et la liste
des champs invalides.`

// Config renvoie la configuration Huma de l'API, partagée par le serveur
// (Routes) et l'export du contrat (Contrat). Ce qu'elle ajoute à la
// configuration par défaut ne sert qu'aux lecteurs du contrat : contact,
// licence, serveurs, et la description de chaque tag.
func Config() huma.Config {
	config := huma.DefaultConfig("API des tâches (Huma)", "1.0.0")
	config.Info.Description = description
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
	// La page /docs est servie par Documentation, et non par Huma.
	config.DocsPath = ""
	return config
}
