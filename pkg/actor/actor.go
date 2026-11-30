package actor

import (
	"fmt"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Actor es quien hace la petición: sirve para decidir permisos y para la auditoría.
type Actor struct {
	UserID uuid.UUID
	Role   string
	IP     string
}

// System es el actor de procesos internos que actúan sin una persona detrás.
var System = Actor{Role: constants.ENUM_ROLE_ADMIN}

// FromContext lee el usuario y el rol que dejó el middleware de autenticación.
func FromContext(ctx *gin.Context) (Actor, bool) {
	rawID, exists := ctx.Get("user_id")
	if !exists {
		return Actor{}, false
	}
	userID, err := uuid.Parse(fmt.Sprintf("%v", rawID))
	if err != nil {
		return Actor{}, false
	}
	role, _ := ctx.Get("role")
	return Actor{UserID: userID, Role: fmt.Sprintf("%v", role), IP: ctx.ClientIP()}, true
}

// OwnsOnly es verdadero para el usuario común, que solo puede tocar lo suyo.
func (a Actor) OwnsOnly() bool {
	return a.Role == constants.ENUM_ROLE_USER
}

// OwnerScope es el dueño al que se limitan las consultas del usuario común; nil si ve todo el tenant.
func (a Actor) OwnerScope() *uuid.UUID {
	if !a.OwnsOnly() {
		return nil
	}
	id := a.UserID
	return &id
}

// CanAccess indica si puede operar sobre algo cuyo dueño es ownerID.
func (a Actor) CanAccess(ownerID uuid.UUID) bool {
	return !a.OwnsOnly() || a.UserID == ownerID
}

// ID devuelve el usuario como puntero, o nil para el actor del sistema.
func (a Actor) ID() *uuid.UUID {
	if a.UserID == uuid.Nil {
		return nil
	}
	id := a.UserID
	return &id
}
