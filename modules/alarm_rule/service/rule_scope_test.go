package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
)

type scopeRepository struct {
	existing int64
	owned    int64
}

func (scopeRepository) Create(context.Context, *entities.AlarmRule) error           { return nil }
func (scopeRepository) Update(context.Context, *entities.AlarmRule, []string) error { return nil }
func (scopeRepository) Delete(context.Context, uuid.UUID) error                     { return nil }
func (scopeRepository) SetActive(context.Context, uuid.UUID, bool) error            { return nil }
func (scopeRepository) FindAll(context.Context, *uuid.UUID) ([]entities.AlarmRule, error) {
	return nil, nil
}
func (scopeRepository) FindByID(context.Context, uuid.UUID, *uuid.UUID) (entities.AlarmRule, error) {
	return entities.AlarmRule{}, nil
}
func (scopeRepository) FindRuleType(context.Context, string) (entities.NotificationType, error) {
	return entities.NotificationType{}, nil
}
func (scopeRepository) ListRuleTypes(context.Context) ([]entities.NotificationType, error) {
	return nil, nil
}
func (r scopeRepository) CountDevices(context.Context, []string) (int64, error) {
	return r.existing, nil
}
func (r scopeRepository) CountOwnedDevices(context.Context, []string, uuid.UUID) (int64, error) {
	return r.owned, nil
}
func (scopeRepository) GeofenceUsable(context.Context, uuid.UUID, *uuid.UUID) (bool, error) {
	return true, nil
}

func TestCheckDevicesForOwnerAndAdmin(t *testing.T) {
	owner := actor.Actor{UserID: uuid.New(), Role: constants.ENUM_ROLE_USER}
	admin := actor.Actor{UserID: uuid.New(), Role: constants.ENUM_ROLE_ADMIN}

	tests := []struct {
		name    string
		repo    scopeRepository
		who     actor.Actor
		imeis   []string
		invalid bool
	}{
		{"usuario sin vehículos", scopeRepository{}, owner, nil, true},
		{"usuario con vehículos propios", scopeRepository{owned: 2}, owner, []string{"1", "2"}, false},
		{"usuario con un vehículo ajeno", scopeRepository{owned: 1}, owner, []string{"1", "2"}, true},
		{"admin con toda la flota", scopeRepository{}, admin, nil, false},
		{"admin con dispositivos existentes", scopeRepository{existing: 2}, admin, []string{"1", "2"}, false},
		{"admin con dispositivo inexistente", scopeRepository{existing: 1}, admin, []string{"1", "2"}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &alarmRuleService{repo: test.repo}
			err := service.checkDevices(context.Background(), test.imeis, test.who)
			if test.invalid {
				if !errors.Is(err, dto.ErrInvalidRule) {
					t.Fatalf("se esperaba ErrInvalidRule, llegó %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}
		})
	}
}

func TestOwnerScope(t *testing.T) {
	id := uuid.New()
	if scope := (actor.Actor{UserID: id, Role: constants.ENUM_ROLE_USER}).OwnerScope(); scope == nil || *scope != id {
		t.Fatal("el usuario común debe quedar limitado a su propio id")
	}
	for _, role := range []string{constants.ENUM_ROLE_ADMIN, constants.ENUM_ROLE_SUPER_ADMIN, constants.ENUM_ROLE_INSTALLER} {
		if (actor.Actor{UserID: id, Role: role}).OwnerScope() != nil {
			t.Fatalf("el rol %s no debe quedar limitado a un dueño", role)
		}
	}
}
