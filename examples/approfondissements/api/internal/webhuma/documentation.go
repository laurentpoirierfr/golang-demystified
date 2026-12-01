package webhuma

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
	"strings"
)

// Version de Stoplight Elements, et empreintes SRI de ses deux fichiers : le
// navigateur refuse un fichier modifié sur le CDN.
const (
	elementsVersion   = "9.0.29"
	elementsScriptSRI = "sha384-enyjBaVmV00WFIo0D7AIVgtZ/4x0idVNWHotG8WUpvQo9HXgMSGAAW2YEOpiJTpP"
	elementsStyleSRI  = "sha384-iVQBHadsD+eV0M5+ubRCEVXrXEBj+BqcuwjUwPoVJc0Pb1fmrhYSAhL+BFProHdV"
)

// Elements configure la page de documentation. Chaque champ correspond à un
// attribut du composant <elements-api> de Stoplight Elements.
type Elements struct {
	Titre            string // titre de l'onglet
	Contrat          string // adresse du contrat OpenAPI (apiDescriptionUrl)
	Disposition      string // « sidebar » (menu à gauche) ou « stacked » (une seule colonne)
	Logo             string // adresse d'un logo, en tête du menu (facultatif)
	SansEssai        bool   // masque « Try It », pour une documentation publique en lecture seule
	SansSchemas      bool   // masque la liste des schémas dans le menu
	SansExport       bool   // masque le bouton d'export du contrat
	EssaiAvecCookies bool   // « Try It » envoie les cookies de session (même origine)
}

//go:embed documentation.html
var pageElements string

var modeleElements = template.Must(template.New("documentation").Parse(pageElements))

// Documentation renvoie le handler de la page Stoplight Elements. La page est
// calculée une fois ; une politique de sécurité (CSP) limite ce qu'elle peut
// charger : Elements depuis unpkg.com, et le contrat depuis l'API elle-même.
func Documentation(e Elements) http.Handler {
	var page bytes.Buffer
	donnees := struct {
		Elements
		Version, ScriptSRI, StyleSRI string
	}{e, elementsVersion, elementsScriptSRI, elementsStyleSRI}
	if err := modeleElements.Execute(&page, donnees); err != nil {
		panic("page de documentation : " + err.Error())
	}

	unpkg := "https://unpkg.com/@stoplight/elements@" + elementsVersion
	csp := strings.Join([]string{
		"default-src 'none'",
		"base-uri 'none'",
		"connect-src 'self'", // le contrat, et les appels de « Try It »
		"img-src 'self' data:",
		"form-action 'none'",
		"frame-ancestors 'none'",
		"script-src " + unpkg + "/web-components.min.js",
		"style-src 'unsafe-inline' " + unpkg + "/styles.min.css",
	}, "; ")

	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", csp)
		w.Write(page.Bytes())
	})
}
