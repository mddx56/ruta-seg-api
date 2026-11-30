package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"
)

const (
	defaultMaxHops      = 3
	requestTimeout      = 3 * time.Second
	resolverUserAgent   = "Mozilla/5.0 (compatible; RutaSegura/1.0)"
	maxLinkLength       = 2048
	redirectStatusFloor = 300
	redirectStatusCeil  = 400
	locationHeader      = "Location"
)

var (
	ErrTooManyRedirects = errors.New("el enlace tiene demasiadas redirecciones")
	ErrLinkUnreachable  = errors.New("no se pudo abrir el enlace")
)

// LinkResolver sigue las redirecciones de un enlace corto sin descargar su contenido y devuelve la dirección final.
type LinkResolver struct {
	client  *http.Client
	policy  LinkPolicy
	maxHops int
}

func NewLinkResolver(policy LinkPolicy, client *http.Client, maxHops int) *LinkResolver {
	if maxHops < 1 {
		maxHops = defaultMaxHops
	}
	return &LinkResolver{client: client, policy: policy, maxHops: maxHops}
}

// NewGoogleLinkResolver arma el resolvedor de producción: política de Google, tiempo límite y sin conexiones a redes privadas.
func NewGoogleLinkResolver() *LinkResolver {
	dialer := &net.Dialer{Timeout: requestTimeout, Control: rejectPrivateAddress}
	client := &http.Client{
		Timeout:       requestTimeout,
		Transport:     &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return NewLinkResolver(NewGoogleLinkPolicy(), client, defaultMaxHops)
}

func rejectPrivateAddress(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return ErrLinkNotAllowed
	}
	return nil
}

func (r *LinkResolver) Resolve(ctx context.Context, raw string) (string, error) {
	if len(raw) == 0 || len(raw) > maxLinkLength {
		return "", ErrLinkNotAllowed
	}
	current, err := url.Parse(raw)
	if err != nil {
		return "", ErrLinkNotAllowed
	}
	if err := r.policy.Allow(current); err != nil {
		return "", err
	}

	for hop := 0; hop <= r.maxHops; hop++ {
		next, err := r.nextLocation(ctx, current)
		if err != nil {
			return "", err
		}
		if next == nil {
			return current.String(), nil
		}
		if err := r.policy.Allow(next); err != nil {
			return "", err
		}
		current = next
	}
	return "", ErrTooManyRedirects
}

// nextLocation pide la dirección y devuelve a dónde redirige, o nil si ya es la final.
func (r *LinkResolver) nextLocation(ctx context.Context, current *url.URL) (*url.URL, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
	if err != nil {
		return nil, ErrLinkUnreachable
	}
	request.Header.Set("User-Agent", resolverUserAgent)

	response, err := r.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLinkUnreachable, err)
	}
	_ = response.Body.Close()

	if response.StatusCode < redirectStatusFloor || response.StatusCode >= redirectStatusCeil {
		return nil, nil
	}
	location := response.Header.Get(locationHeader)
	if location == "" {
		return nil, nil
	}
	target, err := current.Parse(location)
	if err != nil {
		return nil, ErrLinkUnreachable
	}
	return target, nil
}
