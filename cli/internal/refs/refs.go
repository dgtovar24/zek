// Package refs resuelve las referencias entre secretos: ${{NOMBRE}} se cambia
// por el valor de ese otro secreto del mismo entorno. $${{NOMBRE}} es el texto
// literal ${{NOMBRE}}. Es el espejo de frontend/src/shared/lib/refs.ts y los dos
// comparten los casos de docs/ref-vectors.json.
package refs

import (
	"fmt"
	"regexp"
	"strings"
)

// maxSize es lo que puede ocupar un valor resuelto.
const maxSize = 1 << 20

var pattern = regexp.MustCompile(`(\$?)\$\{\{[ \t]*([A-Za-z_][A-Za-z0-9_]*)[ \t]*\}\}`)

// Error explica por qué un secreto no se puede resolver. Nunca lleva valores.
type Error struct{ Kind, Key, Ref string }

// Motivos por los que falla una referencia.
const (
	Unknown = "unknown"
	Cycle   = "cycle"
	Size    = "size"
)

func (e *Error) Error() string {
	switch e.Kind {
	case Unknown:
		return fmt.Sprintf("«%s» usa ${{%s}}, que no existe en este entorno. Si es texto literal, escríbelo con dos dólares: $${{%[2]s}}", e.Key, e.Ref)
	case Cycle:
		return fmt.Sprintf("«%s» y «%s» se usan entre sí: la referencia no termina nunca", e.Key, e.Ref)
	}
	return fmt.Sprintf("«%s» supera 1 MiB al resolver sus referencias", e.Key)
}

// Resolver resuelve los valores de un entorno y recuerda los ya resueltos.
type Resolver struct {
	raw  map[string]string
	done map[string]string
	open map[string]bool
}

// New prepara la resolución de unos valores.
func New(raw map[string]string) *Resolver {
	return &Resolver{raw: raw, done: map[string]string{}, open: map[string]bool{}}
}

// Get devuelve el valor de key con sus referencias resueltas.
func (r *Resolver) Get(key string) (string, error) {
	if v, ok := r.done[key]; ok {
		return v, nil
	}
	raw := r.raw[key]
	r.open[key] = true
	defer delete(r.open, key)
	var out strings.Builder
	last := 0
	for _, m := range pattern.FindAllStringSubmatchIndex(raw, -1) {
		out.WriteString(raw[last:m[0]])
		last = m[1]
		if m[2] != m[3] { // $${{X}}: literal, sin el primer dólar
			out.WriteString(raw[m[0]+1 : m[1]])
			continue
		}
		ref := raw[m[4]:m[5]]
		if _, ok := r.raw[ref]; !ok {
			return "", &Error{Unknown, key, ref}
		}
		if r.open[ref] {
			return "", &Error{Cycle, key, ref}
		}
		v, err := r.Get(ref)
		if err != nil {
			return "", err
		}
		if out.Len()+len(v) > maxSize {
			return "", &Error{Size, key, ref}
		}
		out.WriteString(v)
	}
	out.WriteString(raw[last:])
	r.done[key] = out.String()
	return r.done[key], nil
}

// All resuelve todos los valores.
func All(raw map[string]string) (map[string]string, error) {
	r, out := New(raw), make(map[string]string, len(raw))
	for k := range raw {
		v, err := r.Get(k)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}
