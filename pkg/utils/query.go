package utils

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var ErrInvalidFilter = errors.New("El filtro enviado no es válido.")

// OptionalUUIDQuery lee un filtro UUID de la URL; devuelve nil si no se envió.
func OptionalUUIDQuery(ctx *gin.Context, name string) (*uuid.UUID, error) {
	raw := ctx.Query(name)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, ErrInvalidFilter
	}
	return &id, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`)

// LikePattern arma el patrón "%término%" de un ILIKE escapando los comodines que escribió la persona.
func LikePattern(term string) string {
	return "%" + likeEscaper.Replace(strings.TrimSpace(term)) + "%"
}
