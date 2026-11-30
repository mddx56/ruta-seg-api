package service

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var ErrLinkNotAllowed = errors.New("el enlace no es de Google Maps")

// LinkPolicy decide a qué direcciones puede conectarse el servidor; es la barrera contra SSRF.
type LinkPolicy interface {
	Allow(target *url.URL) error
}

var googleHostPattern = regexp.MustCompile(`^(www\.|maps\.)?google\.[a-z]{2,3}(\.[a-z]{2})?$`)

type googleLinkPolicy struct{}

// NewGoogleLinkPolicy solo admite https hacia los acortadores de Maps y las páginas /maps de Google.
func NewGoogleLinkPolicy() LinkPolicy {
	return googleLinkPolicy{}
}

func (googleLinkPolicy) Allow(target *url.URL) error {
	if target.Scheme != "https" || target.User != nil || (target.Port() != "" && target.Port() != "443") {
		return ErrLinkNotAllowed
	}

	host := strings.ToLower(target.Hostname())
	switch {
	case host == "maps.app.goo.gl":
		return nil
	case host == "goo.gl":
		if strings.HasPrefix(target.Path, "/maps") {
			return nil
		}
	case googleHostPattern.MatchString(host):
		if strings.HasPrefix(host, "maps.") || strings.HasPrefix(target.Path, "/maps") {
			return nil
		}
	}
	return ErrLinkNotAllowed
}
