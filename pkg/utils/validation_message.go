package utils

import (
	"errors"
	"fmt"
	"log"
	"reflect"
	"regexp"
	"strings"

	"github.com/go-playground/validator/v10"
)

const (
	UnreadableBodyMessage = "No pudimos leer los datos enviados. Revisa el formulario e inténtalo de nuevo."
	GenericErrorMessage   = "Ocurrió un problema. Inténtalo de nuevo en unos minutos."
)

type fieldLabel struct {
	text     string
	feminine bool
	unit     string
}

var fieldLabels = map[string]fieldLabel{
	"Name":            {"nombre", false, "letras"},
	"Username":        {"nombre de usuario", false, "letras"},
	"TelpNumber":      {"teléfono", false, "dígitos"},
	"Phone":           {"teléfono", false, "dígitos"},
	"Email":           {"correo electrónico", false, "caracteres"},
	"Password":        {"contraseña", true, "caracteres"},
	"CurrentPassword": {"contraseña actual", true, "caracteres"},
	"NewPassword":     {"contraseña nueva", true, "caracteres"},
	"ConfirmPassword": {"confirmación de la contraseña", true, "caracteres"},
	"Token":           {"código", false, "caracteres"},
	"Otp":             {"código", false, "dígitos"},
}

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func labelFor(field string) fieldLabel {
	if label, found := fieldLabels[field]; found {
		return label
	}
	words := strings.ToLower(camelBoundary.ReplaceAllString(field, "$1 $2"))
	return fieldLabel{text: words, unit: "caracteres"}
}

func (l fieldLabel) subject() string {
	article := "El"
	if l.feminine {
		article = "La"
	}
	return article + " " + l.text
}

func (l fieldLabel) required() string {
	if l.feminine {
		return "obligatoria"
	}
	return "obligatorio"
}

func isTextKind(kind reflect.Kind) bool {
	return kind == reflect.String
}

func humanizeFieldError(fieldError validator.FieldError) string {
	label := labelFor(fieldError.Field())
	subject := label.subject()

	switch fieldError.Tag() {
	case "required":
		return fmt.Sprintf("%s es %s.", subject, label.required())
	case "min":
		if isTextKind(fieldError.Kind()) {
			return fmt.Sprintf("%s debe tener mínimo %s %s.", subject, fieldError.Param(), label.unit)
		}
		return fmt.Sprintf("%s debe ser mínimo %s.", subject, fieldError.Param())
	case "max":
		if isTextKind(fieldError.Kind()) {
			return fmt.Sprintf("%s no puede tener más de %s %s.", subject, fieldError.Param(), label.unit)
		}
		return fmt.Sprintf("%s no puede ser mayor a %s.", subject, fieldError.Param())
	case "len":
		return fmt.Sprintf("%s debe tener exactamente %s %s.", subject, fieldError.Param(), label.unit)
	case "email":
		return fmt.Sprintf("%s no es válido. Escríbelo así: nombre@correo.com.", subject)
	case "eqfield", "eqcsfield":
		return fmt.Sprintf("%s no coincide.", subject)
	case "oneof":
		return fmt.Sprintf("%s no tiene un valor permitido.", subject)
	default:
		return fmt.Sprintf("%s no es válido.", subject)
	}
}

// HumanizeBindingError convierte el error de ShouldBind en una frase que cualquier persona entienda.
func HumanizeBindingError(err error) string {
	if err == nil {
		return ""
	}

	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		messages := make([]string, 0, len(validationErrors))
		for _, fieldError := range validationErrors {
			messages = append(messages, humanizeFieldError(fieldError))
		}
		return strings.Join(messages, " ")
	}

	return UnreadableBodyMessage
}

// FriendlyError devuelve el texto de un error de negocio conocido; cualquier otro error
// (base de datos, red, código) se registra en el log y se reemplaza por un mensaje genérico.
func FriendlyError(err error, known []error) string {
	if err == nil {
		return ""
	}

	for _, knownErr := range known {
		if errors.Is(err, knownErr) {
			return knownErr.Error()
		}
	}

	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		return HumanizeBindingError(err)
	}

	log.Printf("[error] %v", err)
	return GenericErrorMessage
}
