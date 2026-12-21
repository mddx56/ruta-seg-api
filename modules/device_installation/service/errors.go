package service

import "errors"

var (
	ErrInstallerInvalid        = errors.New("Tu usuario no es válido para registrar instalaciones.")
	ErrDeviceNotRegistered     = errors.New("Ese dispositivo no está registrado.")
	ErrVehicleNotFound         = errors.New("No encontramos ese vehículo.")
	ErrDeviceAlreadyInstalled  = errors.New("Ese dispositivo ya está instalado en otro vehículo. Desinstálalo primero.")
	ErrVehicleHasDevice        = errors.New("Ese vehículo ya tiene un dispositivo instalado. Desinstálalo primero.")
	ErrDeviceInactive          = errors.New("Ese dispositivo está desactivado.")
	ErrVehicleInactive         = errors.New("Ese vehículo está desactivado.")
	ErrInstallationNotFound    = errors.New("No encontramos esa instalación.")
	ErrAlreadyUninstalled      = errors.New("Esa instalación ya fue desinstalada.")
	ErrHistoryFilterRequired   = errors.New("Indica el dispositivo o el vehículo del que quieres ver el historial.")
)

// KnownErrors son los errores de negocio que se muestran tal cual a quien usa la API.
var KnownErrors = []error{
	ErrInstallerInvalid,
	ErrDeviceNotRegistered,
	ErrVehicleNotFound,
	ErrDeviceAlreadyInstalled,
	ErrVehicleHasDevice,
	ErrDeviceInactive,
	ErrVehicleInactive,
	ErrInstallationNotFound,
	ErrAlreadyUninstalled,
	ErrHistoryFilterRequired,
}
