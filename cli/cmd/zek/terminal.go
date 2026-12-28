package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/term"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

// terminal pregunta directamente a la consola, para que la entrada estándar
// quede libre para recibir valores.
type terminal struct {
	in, out *os.File
	lines   *bufio.Reader
	off     bool // no preguntar aunque haya consola
}

var errNoTerminal = errors.New("hace falta una terminal interactiva")

func (t *terminal) open() error {
	if t.off {
		return errNoTerminal
	}
	if t.in != nil {
		return nil
	}
	if t.off {
		return errNoTerminal
	}
	in, out, err := console()
	if err != nil {
		return errNoTerminal
	}
	t.in, t.out, t.lines = in, out, bufio.NewReader(in)
	return nil
}

func (t *terminal) printf(format string, args ...any) { fmt.Fprintf(t.out, format, args...) } //nolint:errcheck // mensajes a la consola

// ask lee una línea visible.
func (t *terminal) ask(prompt string) (string, error) {
	if err := t.open(); err != nil {
		return "", err
	}
	t.printf("%s", prompt)
	s, err := t.lines.ReadString('\n')
	return strings.TrimSpace(s), err
}

// secret lee sin mostrar lo que se escribe. Si se interrumpe, devuelve la
// consola a su estado normal antes de salir.
func (t *terminal) secret(prompt string) (string, error) {
	if err := t.open(); err != nil {
		return "", err
	}
	fd := int(t.in.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", errNoTerminal
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	done := make(chan struct{})
	defer func() { signal.Stop(stop); close(done) }()
	go func() {
		select {
		case <-stop:
			_ = term.Restore(fd, state)
			t.printf("\n")
			os.Exit(130)
		case <-done:
		}
	}()
	t.printf("%s", prompt)
	b, err := term.ReadPassword(fd)
	t.printf("\n")
	defer clear(b)
	return string(b), err
}

// choose muestra una lista numerada y devuelve el índice elegido.
func (t *terminal) choose(title string, options []string) (int, error) {
	if len(options) == 1 {
		return 0, nil
	}
	if err := t.open(); err != nil {
		return 0, err
	}
	t.printf("%s\n", title)
	for i, o := range options {
		t.printf("  %d) %s\n", i+1, client.Clean(o))
	}
	for {
		s, err := t.ask("Número: ")
		if err != nil {
			return 0, err
		}
		var n int
		if _, err := fmt.Sscan(s, &n); err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
	}
}

// askTrust pide confirmar la huella de alguien cuya clave se ve por primera vez.
func (a *app) askTrust(username, fingerprint string) (vault.Trust, error) {
	username = client.Clean(username)
	if a.tty.open() != nil {
		return vault.Reject, fmt.Errorf("la clave de este entorno la compartió %s, cuya huella aún no has confirmado. Ábrelo una vez en la web o en una terminal interactiva", username)
	}
	a.tty.printf("\nLa clave de este entorno la compartió %s y es la primera vez que la usas.\nSu huella es:\n\n    %s\n\nPídele que te la lea por otro canal y compárala.\n", username, fingerprint)
	for {
		s, err := a.tty.ask("¿Coincide? [s] sí, comprobada · [d] continuar y comprobarla después · [n] cancelar: ")
		if err != nil {
			return vault.Reject, err
		}
		switch strings.ToLower(s) {
		case "s", "si", "sí":
			return vault.Verified, nil
		case "d":
			return vault.Seen, nil
		case "n", "no":
			return vault.Reject, nil
		}
	}
}

func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }
