// Package client habla con la API de Zek. Nunca recibe claves de cifrado ni
// secretos en claro: todo lo que pasa por aquí ya va cifrado.
package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// apiVersion es la de backend/internal/http/version.go. Suben a la vez.
const apiVersion = 2

const apiHeader = "X-Zek-Api"

// ErrOldServer evita trabajar a medias con un servidor anterior, que por
// ejemplo borraría para siempre lo que aquí se anuncia como papelera.
var ErrOldServer = errors.New("el servidor de Zek es más antiguo que este programa. Hay que actualizar el servidor o usar la misma versión que él")

const defaultMaxBody = 512 << 20

// Error es una respuesta de error de la API.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"error"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// IsCode indica si err es un error de la API con ese código.
func IsCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// ErrNotModified indica que la respuesta sería la misma que la de ETag.
var ErrNotModified = errors.New("no hay cambios")

// Client es un cliente autenticado (o anónimo, si bearer está vacío).
type Client struct {
	base, bearer, agent string
	http                *http.Client

	// ETag identifica la última respuesta. Si se define antes de un GET y nada
	// ha cambiado desde entonces, Do devuelve ErrNotModified. Quien lo use no
	// debe compartir el cliente entre peticiones simultáneas.
	ETag string
	// MaxBody acota lo que se acepta del servidor.
	MaxBody int64
}

// ParseServer valida la dirección del servidor y devuelve solo su origen.
// HTTP sin cifrar se admite únicamente hacia el propio equipo.
func ParseServer(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("la dirección del servidor debe tener la forma https://zek.ejemplo.com")
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", fmt.Errorf("el servidor debe usar https")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// New prepara un cliente para la CLI. Si caCert no está vacío, solo se confía
// en esa autoridad y no en las del sistema.
func New(server, caCert, bearer, version string) (*Client, error) {
	var pem []byte
	if caCert != "" {
		var err error
		if pem, err = os.ReadFile(caCert); err != nil {
			return nil, err
		}
	}
	c, err := NewAgent(server, pem, bearer, fmt.Sprintf("zek-cli/%s (%s/%s)", version, runtime.GOOS, runtime.GOARCH))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", caCert, err)
	}
	return c, nil
}

// NewAgent es New con la autoridad en memoria (nil: las del sistema) y el
// nombre con el que el programa aparecerá en la auditoría.
func NewAgent(server string, caPEM []byte, bearer, agent string) (*Client, error) {
	conf := &tls.Config{MinVersion: tls.VersionTLS12}
	if caPEM != nil {
		conf.RootCAs = x509.NewCertPool()
		if !conf.RootCAs.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("no contiene certificados PEM")
		}
	}
	return &Client{
		base: server, bearer: bearer, agent: agent, MaxBody: defaultMaxBody,
		http: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment, TLSClientConfig: conf, ForceAttemptHTTP2: true,
				TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
			},
			// La API no redirige. Seguir una redirección podría llevar la
			// credencial a otro sitio.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Close suelta las conexiones que hayan quedado abiertas.
func (c *Client) Close() { c.http.CloseIdleConnections() }

// Do envía in como JSON y decodifica la respuesta en out. Ambos son opcionales.
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		defer clear(b)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1"+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("X-Zek-Client", "cli")
	req.Header.Set(apiHeader, strconv.Itoa(apiVersion))
	asked := method == http.MethodGet && c.ETag != ""
	if asked {
		req.Header.Set("If-None-Match", c.ETag)
	}
	res, err := c.http.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("no se puede conectar con %s: %w", c.base, err)
	}
	defer res.Body.Close() //nolint:errcheck // solo lectura
	if asked && res.StatusCode == http.StatusNotModified {
		return ErrNotModified
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, c.MaxBody+1))
	if err != nil {
		return fmt.Errorf("la respuesta de %s se cortó: %w", c.base, err)
	}
	if int64(len(raw)) > c.MaxBody {
		return fmt.Errorf("la respuesta de %s es demasiado grande", c.base)
	}
	theirs, _ := strconv.Atoi(res.Header.Get(apiHeader))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		e := &Error{Status: res.StatusCode}
		if json.Unmarshal(raw, e) != nil || e.Message == "" {
			e.Message = fmt.Sprintf("%s respondió con el estado %d. ¿Es un servidor de Zek?", c.base, res.StatusCode)
		} else if theirs < apiVersion {
			return ErrOldServer
		}
		e.Message = Clean(e.Message)
		return e
	}
	if theirs < apiVersion {
		return ErrOldServer
	}
	c.ETag = res.Header.Get("ETag")
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s no respondió como un servidor de Zek: %w", c.base, err)
	}
	return nil
}

// Clean quita los caracteres de control de un texto ajeno, para que no pueda
// manipular la terminal con secuencias de escape.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}
