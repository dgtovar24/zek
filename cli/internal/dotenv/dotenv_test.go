package dotenv

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

type vectors struct {
	Parse []struct {
		Text    string      `json:"text"`
		Entries [][2]string `json:"entries"`
		Invalid []int       `json:"invalid"`
	} `json:"parse"`
	Roundtrip []string `json:"roundtrip"`
}

func load(t *testing.T) (v vectors) {
	t.Helper()
	b, err := os.ReadFile("../../../docs/dotenv-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParse(t *testing.T) {
	for _, c := range load(t).Parse {
		entries, invalid := Parse(c.Text)
		var want []Entry
		for _, e := range c.Entries {
			want = append(want, Entry{e[0], e[1]})
		}
		if !slices.Equal(entries, want) || !slices.Equal(invalid, c.Invalid) {
			t.Errorf("%q:\n  %q %v\nse esperaba\n  %q %v", c.Text, entries, invalid, want, c.Invalid)
		}
	}
}

func TestFormat(t *testing.T) {
	var in []Entry
	for i, v := range load(t).Roundtrip {
		in = append(in, Entry{fmt.Sprintf("K%d", i), v})
	}
	out, invalid := Parse(Format(in))
	if !slices.Equal(in, out) || invalid != nil {
		t.Fatalf("no coincide:\n%q\n%q %v", in, out, invalid)
	}
}

func FuzzRoundtrip(f *testing.F) {
	f.Add("a'b\"c\\\n")
	f.Fuzz(func(t *testing.T, v string) {
		out, invalid := Parse(Format([]Entry{{"K", v}, {"Z", "1"}}))
		if invalid != nil || len(out) != 2 || out[0].Value != v {
			t.Fatalf("%q -> %q %v", v, out, invalid)
		}
	})
}
