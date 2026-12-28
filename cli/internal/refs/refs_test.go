package refs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestVectors(t *testing.T) {
	b, err := os.ReadFile("../../../docs/ref-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		Cases []struct {
			Values, Resolved map[string]string
			Errors           map[string][3]string
		}
	}
	if err := json.Unmarshal(b, &in); err != nil || len(in.Cases) == 0 {
		t.Fatal(err)
	}
	for i, c := range in.Cases {
		r := New(c.Values)
		for k := range c.Values {
			got, err := r.Get(k)
			var e *Error
			if want, bad := c.Errors[k]; bad {
				if !errors.As(err, &e) || *e != (Error{want[0], want[1], want[2]}) {
					t.Errorf("%d %s: %v", i, k, err)
				}
			} else if want, ok := c.Resolved[k]; !ok || err != nil || got != want {
				t.Errorf("%d %s: %q, %v", i, k, got, err)
			}
		}
		if _, err := All(c.Values); (err != nil) != (len(c.Errors) > 0) {
			t.Errorf("%d: %v", i, err)
		}
	}
}

// Una cadena de referencias que se duplica en cada paso no debe agotar la memoria.
func TestSizeLimit(t *testing.T) {
	v := map[string]string{"A0": strings.Repeat("x", 1024)}
	for i := range 40 {
		v[fmt.Sprintf("A%d", i+1)] = fmt.Sprintf("${{A%d}}${{A%[1]d}}", i)
	}
	_, err := New(v).Get("A40")
	var e *Error
	if !errors.As(err, &e) || e.Kind != Size {
		t.Fatal(err)
	}
}
