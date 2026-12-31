package entities

import "testing"

func TestNotificationTypeEnabledFor(t *testing.T) {
	on, off := &NotificationPreference{Enabled: true}, &NotificationPreference{Enabled: false}
	cases := []struct {
		name       string
		kind       NotificationType
		preference *NotificationPreference
		want       bool
	}{
		{"sin preferencia sigue el default encendido", NotificationType{DefaultEnabled: true}, nil, true},
		{"sin preferencia sigue el default apagado", NotificationType{}, nil, false},
		{"el usuario la apagó", NotificationType{DefaultEnabled: true}, off, false},
		{"el usuario la encendió", NotificationType{}, on, true},
		{"obligatoria no se apaga", NotificationType{Mandatory: true}, off, true},
	}
	for _, c := range cases {
		if got := c.kind.EnabledFor(c.preference); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
