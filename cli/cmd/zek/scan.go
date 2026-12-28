package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func (a *app) scanCmd() *cobra.Command {
	var all, hook, install bool
	cmd := &cobra.Command{
		Use:   "scan [archivo o carpeta...]",
		Short: "Busca valores de tus secretos en el código antes de publicarlo",
		Long: `Busca los valores de los secretos de este proyecto en lo que vas a confirmar
con git (git add). La búsqueda se hace en este equipo: no se envía código a
ningún sitio. También los reconoce en base64, codificados para una URL o
escapados en JSON.

Dice en qué línea están y cómo se llaman, nunca cuánto valen, y termina con el
código 1 si encuentra alguno. Los secretos con la etiqueta «público» no se
buscan.`,
		Example: "  zek scan\n  zek scan --all\n  zek scan dist/\n  zek scan --install-hook",
		RunE: func(cmd *cobra.Command, args []string) error {
			if install {
				return installHook()
			}
			var texts []text
			var err error
			switch {
			case all && len(args) > 0:
				return errors.New("usa --all o una lista de archivos, no las dos cosas")
			case all:
				texts, err = trackedFiles()
			case len(args) > 0:
				texts, err = readPaths(args)
			default:
				texts, err = stagedLines()
			}
			if err != nil {
				return err
			}
			if len(texts) == 0 {
				if !hook {
					fmt.Fprintln(os.Stderr, "No hay nada que revisar. Añade cambios con git add o usa --all.")
				}
				return nil
			}
			a.tty.off = hook // un commit no debe quedarse esperando respuestas
			s, err := a.needles(cmd.Context(), hook)
			if err != nil {
				if hook {
					fmt.Fprintf(os.Stderr, "zek: no se han podido buscar secretos en este commit: %s\n", a.explain(err))
					return nil
				}
				return err
			}
			found := s.search(texts)
			for _, f := range found {
				fmt.Printf("%s:%d  %s\n", client.Clean(f.path), f.line, client.Clean(f.names))
			}
			if len(found) > 0 {
				fmt.Fprintf(os.Stderr, "\nzek: %s de secretos en el código. Quítalos y léelos del entorno con «zek run».\nSi ya se publicaron, cámbialos. Si alguno no es secreto, ponle la etiqueta «público» en Zek.\n", plural(len(found), "aparición", "apariciones"))
				return exitCode(1)
			}
			if !hook {
				fmt.Fprintf(os.Stderr, "Ningún secreto en %s.\n", plural(len(texts), "archivo", "archivos"))
				if n := len(s.skipped); n > 0 {
					slices.Sort(s.skipped)
					fmt.Fprintf(os.Stderr, "Sin buscar por ser cortos, comunes o públicos: %s.\n", client.Clean(strings.Join(slices.Compact(s.skipped), ", ")))
				}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&all, "all", false, "revisa todos los archivos del repositorio, no solo lo preparado")
	f.BoolVar(&install, "install-hook", false, "revisa cada commit de este repositorio automáticamente")
	f.BoolVar(&hook, "hook", false, "modo para git: si no puede revisar, avisa y deja seguir")
	return cmd
}

// ----------------------------------------------------------------- Qué buscar

// scanner son los textos que delatan un secreto y cómo se llama cada uno.
type scanner struct {
	names   map[string][]string // texto → «NOMBRE (entorno)»
	skipped []string
}

// needles abre todos los entornos a los que llega la persona. En modo hook
// sigue con los demás si alguno no se puede abrir.
func (a *app) needles(ctx context.Context, hook bool) (*scanner, error) {
	s := &scanner{names: map[string][]string{}}
	if err := a.serviceToken(); err != nil {
		return nil, err
	}
	if a.token != nil {
		e, err := a.open(ctx, "")
		if err != nil {
			return nil, err
		}
		defer e.Close()
		return s, s.env(e)
	}
	p, err := findProject()
	if err != nil {
		return nil, err
	}
	v, info, err := a.project(ctx, p)
	if err != nil {
		return nil, err
	}
	for _, x := range info.Environments {
		if !x.HasKey {
			continue
		}
		err := func() error {
			e, err := v.Open(ctx, p.OrgID, info, x.Slug)
			if err != nil {
				return err
			}
			defer e.Close()
			if err := e.LoadPersonal(ctx); err != nil {
				return err
			}
			return s.env(e)
		}()
		if err != nil && !hook {
			return nil, err
		} else if err != nil {
			fmt.Fprintf(os.Stderr, "zek: no se han buscado los secretos de «%s»: %s\n", client.Clean(x.Slug), a.explain(err))
		}
	}
	return s, nil
}

// env añade los secretos de un entorno abierto, con las referencias resueltas.
func (s *scanner) env(e *vault.Env) error {
	mine := e.Personal
	e.Personal = nil
	team, err := e.Values()
	if err != nil {
		return err
	}
	public := map[string]bool{}
	for _, x := range e.Secrets {
		public[x.Key] = slices.ContainsFunc(x.Tags, func(t string) bool {
			return slices.Contains([]string{"público", "publico", "public"}, strings.ToLower(t))
		})
	}
	for k, v := range team {
		s.add(k, v, e.Slug, public[k])
	}
	if e.Personal = mine; len(mine) == 0 {
		return nil
	}
	own, err := e.Values()
	if err != nil {
		return err
	}
	for k, v := range own {
		if v != team[k] {
			s.add(k, v, e.Slug+", personal", public[k])
		}
	}
	return nil
}

// common son valores habituales que aparecen en cualquier código.
var common = regexp.MustCompile(`(?i)^(development|production|localhost(:\d+)?|(127|0)\.0\.0\.\d(:\d+)?|postgres(ql)?|password|changeme|undefined|disabled|[a-z]{2}-[a-z]+-\d)$`)

// opaque reconoce una línea de una clave PEM o parecida.
var opaque = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{40,}$`)

func (s *scanner) add(key, value, env string, public bool) {
	v := strings.TrimSpace(value)
	if public || len(v) < 8 || common.MatchString(v) || plainURL(v) {
		if v != "" {
			s.skipped = append(s.skipped, key)
		}
		return
	}
	forms := []string{v, url.QueryEscape(v), url.PathEscape(v),
		strings.TrimRight(base64.StdEncoding.EncodeToString([]byte(value)), "="), strings.TrimRight(base64.URLEncoding.EncodeToString([]byte(value)), "=")}
	if b, err := json.Marshal(v); err == nil {
		forms = append(forms, string(b[1:len(b)-1]))
	}
	if strings.Contains(v, "\n") {
		for line := range strings.Lines(v) { // una clave PEM pegada a medias
			if line = strings.TrimSpace(line); opaque.MatchString(line) {
				forms = append(forms, line)
			}
		}
	}
	slices.Sort(forms)
	name := fmt.Sprintf("%s (%s)", key, env)
	for _, f := range slices.Compact(forms) {
		if !slices.Contains(s.names[f], name) {
			s.names[f] = append(s.names[f], name)
		}
	}
}

// plainURL es una dirección sin nada que esconder: ni usuario, ni ruta, ni
// parámetros.
func plainURL(v string) bool {
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == ""
}

// ---------------------------------------------------------------- Dónde buscar

// text es un archivo, o las líneas que se le añaden. lines dice qué número
// tiene cada una; nil es del 1 en adelante.
type text struct {
	path  string
	body  []byte
	lines []int
}

type finding struct {
	path  string
	line  int
	names string
}

func (s *scanner) search(texts []text) (out []finding) {
	for _, t := range texts {
		lines := map[int][]string{}
		for needle, names := range s.names {
			for from := 0; ; {
				i := bytes.Index(t.body[from:], []byte(needle))
				if i < 0 {
					break
				}
				from += i
				n := bytes.Count(t.body[:from], []byte("\n"))
				if t.lines != nil {
					n = t.lines[n]
				} else {
					n++
				}
				lines[n] = append(lines[n], names...)
				from += len(needle)
			}
		}
		for n, names := range lines {
			slices.Sort(names)
			out = append(out, finding{t.path, n, strings.Join(slices.Compact(names), ", ")})
		}
	}
	slices.SortFunc(out, func(a, b finding) int { return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.line, b.line)) })
	return out
}

func git(args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // argumentos fijos
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("hace falta git para saber qué revisar. También puedes indicar archivos: zek scan src/")
	} else if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("git ha fallado: %s", client.Clean(first))
	}
	return out, nil
}

// stagedLines son las líneas que añade el próximo commit.
func stagedLines() ([]text, error) {
	out, err := git("diff", "--cached", "--unified=0", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-relative", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/")
	if err != nil {
		return nil, err
	}
	return parseDiff(out)
}

var hunk = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// parseDiff se queda con las líneas añadidas. Cuenta las de cada bloque para no
// confundir una línea de código que empiece por «+++» con una cabecera.
func parseDiff(diff []byte) (out []text, err error) {
	number := func(s []byte, missing int) int {
		if s == nil {
			return missing
		}
		n, _ := strconv.Atoi(string(s)) // la expresión ya exige cifras
		return n
	}
	path, removed, added, line := "", 0, 0, 0
	for l := range bytes.Lines(diff) {
		if removed > 0 && l[0] == '-' {
			removed--
			continue
		}
		if added > 0 && l[0] == '+' {
			added--
			t := &out[len(out)-1]
			t.body = append(append(t.body, bytes.TrimRight(l[1:], "\r\n")...), '\n')
			t.lines = append(t.lines, line)
			line++
			continue
		}
		if name, ok := bytes.CutPrefix(l, []byte("+++ ")); ok {
			path = strings.TrimRight(string(name), "\t\r\n")
			if strings.HasPrefix(path, `"`) { // git entrecomilla los nombres raros
				if path, err = strconv.Unquote(path); err != nil {
					return nil, fmt.Errorf("no se entiende la salida de git: %w", err)
				}
			}
			path = strings.TrimPrefix(path, "b/")
			continue
		}
		if m := hunk.FindSubmatch(l); m != nil {
			removed, line, added = number(m[1], 1), number(m[2], 0), number(m[3], 1)
			if added > 0 && (len(out) == 0 || out[len(out)-1].path != path) {
				out = append(out, text{path: path, lines: []int{}})
			}
		}
	}
	return out, nil
}

// trackedFiles son todos los archivos del repositorio, tal como están en disco.
func trackedFiles() ([]text, error) {
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	root := strings.TrimRight(string(top), "\r\n")
	list, err := git("-C", root, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	var out []text
	for name := range strings.SplitSeq(strings.TrimRight(string(list), "\x00"), "\x00") {
		t, err := readFile(filepath.Join(root, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue // borrado, pero aún sin confirmar
		} else if err != nil {
			return nil, err
		}
		if t != nil {
			t.path = name
			out = append(out, *t)
		}
	}
	return out, nil
}

func readPaths(paths []string) (out []text, err error) {
	for _, p := range paths {
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			t, err := readFile(path)
			if t != nil {
				out = append(out, *t)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// readFile lee un archivo normal. No sigue enlaces ni abre carpetas de submódulos.
func readFile(path string) (*text, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, err
	}
	b, err := os.ReadFile(path)
	return &text{path: path, body: b}, err
}

// ----------------------------------------------------------------------- Hook

const hookScript = `#!/bin/sh
# Instalado por «zek scan --install-hook»: busca secretos antes de cada commit.
command -v zek >/dev/null 2>&1 || {
	echo "zek no está instalado: no se han buscado secretos en este commit" >&2
	exit 0
}
exec zek scan --hook
`

func installHook() error {
	out, err := git("rev-parse", "--show-toplevel", "--git-path", "hooks/pre-commit")
	if err != nil {
		return err
	}
	root, path, _ := strings.Cut(strings.TrimRight(string(out), "\r\n"), "\n")
	path = strings.TrimSpace(path)
	if _, err := os.Stat(filepath.Join(strings.TrimSpace(root), projectFile)); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s tiene que estar en la raíz del repositorio (%s) para revisar los commits", projectFile, strings.TrimSpace(root))
	}
	old, err := os.ReadFile(path)
	switch {
	case err == nil && string(old) == hookScript:
		fmt.Println("Ya estaba instalado.")
		return nil
	case err == nil:
		return fmt.Errorf("ya tienes un hook en %s. Añádele esta línea: zek scan --hook || exit 1", path)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // los permisos que usa git
		return err
	}
	if err := os.WriteFile(path, []byte(hookScript), 0o755); err != nil { //nolint:gosec // git exige que sea ejecutable
		return err
	}
	fmt.Printf("Listo: cada commit se revisará antes de crearse. Para quitarlo, borra %s.\n", path)
	return nil
}
