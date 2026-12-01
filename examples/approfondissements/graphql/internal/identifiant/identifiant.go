// Package identifiant fait correspondre le type GraphQL ID aux identifiants
// SQL (int64), que gqlgen ne propose pas : gqlgen.yml désigne ce package, et
// gqlgen appelle MarshalID et UnmarshalID.
package identifiant

import (
	"fmt"
	"io"
	"strconv"

	"github.com/99designs/gqlgen/graphql"
)

// MarshalID écrit un identifiant : en GraphQL, un ID est une chaîne.
func MarshalID(id int64) graphql.Marshaler {
	return graphql.WriterFunc(func(w io.Writer) {
		io.WriteString(w, strconv.Quote(strconv.FormatInt(id, 10)))
	})
}

// UnmarshalID lit un identifiant, écrit en chaîne ("3") ou en nombre (3).
func UnmarshalID(v any) (int64, error) {
	if s, ok := v.(string); ok {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("identifiant invalide : %q", s)
		}
		return id, nil
	}
	return graphql.UnmarshalInt64(v)
}
