// Package db contient les requêtes SQL de l'exemple, et le code que sqlc en
// génère (fichiers *.gen.go).
package db

import _ "embed"

// Schema crée les tables ; c'est aussi le schéma que lit sqlc.
//
//go:embed schema.sql
var Schema string
