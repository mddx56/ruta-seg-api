package actor

import (
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
)

func TestUserOnlyAccessesOwnResources(t *testing.T) {
	owner, stranger := uuid.New(), uuid.New()
	user := Actor{UserID: owner, Role: constants.ENUM_ROLE_USER}

	if !user.CanAccess(owner) {
		t.Error("el usuario debe poder acceder a lo suyo")
	}
	if user.CanAccess(stranger) {
		t.Error("el usuario no debe acceder a lo de otro")
	}
	if !user.OwnsOnly() {
		t.Error("el rol user solo opera lo suyo")
	}
}

func TestPrivilegedRolesAccessEverything(t *testing.T) {
	for _, role := range []string{constants.ENUM_ROLE_ADMIN, constants.ENUM_ROLE_INSTALLER, constants.ENUM_ROLE_SUPER_ADMIN} {
		who := Actor{UserID: uuid.New(), Role: role}
		if who.OwnsOnly() || !who.CanAccess(uuid.New()) {
			t.Errorf("el rol %s debe acceder a recursos de otros usuarios", role)
		}
	}
}

func TestSystemActorHasNoID(t *testing.T) {
	if System.ID() != nil {
		t.Error("el actor del sistema no tiene usuario")
	}
}
