package utils

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-playground/validator/v10"
)

type signupPayload struct {
	Name       string  `binding:"required,min=2,max=100"`
	Username   *string `binding:"omitzero,min=4,max=20"`
	TelpNumber string  `binding:"omitempty,min=7,max=20"`
	Email      string  `binding:"required,email"`
	Password   string  `binding:"required,min=4"`
}

func validate(t *testing.T, payload signupPayload) error {
	t.Helper()
	engine := validator.New()
	engine.SetTagName("binding")
	return engine.Struct(payload)
}

func text(value string) *string { return &value }

func TestHumanizeBindingError(t *testing.T) {
	valid := signupPayload{Name: "Ana", Email: "ana@correo.com", Password: "abcd"}

	cases := []struct {
		name    string
		mutate  func(p *signupPayload)
		message string
	}{
		{"username corto", func(p *signupPayload) { p.Username = text("jpn") }, "El nombre de usuario debe tener mínimo 4 letras."},
		{"username largo", func(p *signupPayload) { p.Username = text("unnombredeusuariomuylargo") }, "El nombre de usuario no puede tener más de 20 letras."},
		{"nombre vacío", func(p *signupPayload) { p.Name = "" }, "El nombre es obligatorio."},
		{"correo inválido", func(p *signupPayload) { p.Email = "ana" }, "El correo electrónico no es válido. Escríbelo así: nombre@correo.com."},
		{"contraseña corta", func(p *signupPayload) { p.Password = "ab" }, "La contraseña debe tener mínimo 4 caracteres."},
		{"contraseña vacía", func(p *signupPayload) { p.Password = "" }, "La contraseña es obligatoria."},
		{"teléfono corto", func(p *signupPayload) { p.TelpNumber = "123" }, "El teléfono debe tener mínimo 7 dígitos."},
	}

	for _, testCase := range cases {
		payload := valid
		testCase.mutate(&payload)
		if got := HumanizeBindingError(validate(t, payload)); got != testCase.message {
			t.Errorf("%s: obtuvo %q, esperado %q", testCase.name, got, testCase.message)
		}
	}
}

func TestUsernameIsReallyOptional(t *testing.T) {
	base := signupPayload{Name: "Ana", Email: "ana@correo.com", Password: "abcd"}

	if err := validate(t, base); err != nil {
		t.Errorf("sin username debe pasar: %v", err)
	}
	blank := base
	blank.Username = text("")
	if err := validate(t, blank); err != nil {
		t.Errorf("username vacío debe pasar: %v", err)
	}
	valid := base
	valid.Username = text("juan")
	if err := validate(t, valid); err != nil {
		t.Errorf("username válido debe pasar: %v", err)
	}
}

func TestHumanizeMultipleErrors(t *testing.T) {
	got := HumanizeBindingError(validate(t, signupPayload{Username: text("jpn")}))
	for _, expected := range []string{"El nombre es obligatorio.", "El nombre de usuario debe tener mínimo 4 letras.", "La contraseña es obligatoria."} {
		if !contains(got, expected) {
			t.Errorf("falta %q en %q", expected, got)
		}
	}
}

func TestHumanizeNonValidationError(t *testing.T) {
	if got := HumanizeBindingError(errors.New("invalid character '}' looking for beginning of object key string")); got != UnreadableBodyMessage {
		t.Errorf("un error técnico no debe mostrarse: %q", got)
	}
}

func TestFriendlyError(t *testing.T) {
	known := errors.New("Ese correo ya está registrado.")

	if got := FriendlyError(fmt.Errorf("al guardar: %w", known), []error{known}); got != known.Error() {
		t.Errorf("error conocido envuelto: %q", got)
	}
	if got := FriendlyError(errors.New("pq: duplicate key value violates unique constraint"), []error{known}); got != GenericErrorMessage {
		t.Errorf("un error de base de datos no debe llegar al usuario: %q", got)
	}
}

func contains(text, part string) bool {
	return len(part) == 0 || (len(text) >= len(part) && indexOf(text, part) >= 0)
}

func indexOf(text, part string) int {
	for i := 0; i+len(part) <= len(text); i++ {
		if text[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}
