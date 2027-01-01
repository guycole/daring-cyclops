package galaxy

import (
	"strings"
	"testing"

	"github.com/guycole/daring-cyclops/config"
)

func TestStandardGalaxy(t *testing.T) {
	for _, tc := range []struct {
		name, spans string
		sectors     int
	}{
		{"empty", "[]", 0},
		{"with gate", "[{y: 37, x_min: 36, x_max: 38}]", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const fixture = `width: 75
height: 75
stargates: [[37, 37]]
generation:
  bases_per_side: 10
  neutral_planets: 60
  stars: {min: 100, max: 350, step: 5}
  black_holes: {min: 10, max: 50, step: 1}
void: `
			l, err := Parse(fixture + tc.spans)
			if err != nil {
				t.Fatal(err)
			}
			m := l.Generate(42, true)
			n := 0
			for _, col := range m {
				for _, s := range col {
					if s.Void {
						n++
					}
				}
			}
			if n != tc.sectors || m[37][37].Object != Gate {
				t.Fatalf("got %d Void sectors, central sector %+v", n, m[37][37])
			}
			if n > 0 && (!((m[36][37].Object == Planet && m[38][37].Object == Star) || (m[38][37].Object == Planet && m[36][37].Object == Star)) || !m[37][37].Void) {
				t.Fatal("missing Void objects")
			}
		})
	}
}

func TestStandardLayoutSeeds(t *testing.T) {
	l, err := Parse(config.GalaxyYAML)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.inside)+len(l.outside) != Size*Size-9 {
		t.Fatal("unexpected free sector count")
	}
	seenStars, seenHoles := map[int]bool{}, map[int]bool{}
	for seed := range uint64(100) {
		m := l.Generate(seed, true)
		if *m != *l.Generate(seed, true) {
			t.Fatal("seed replay differs")
		}
		off := l.Generate(seed, false)
		counts := map[Object]int{}
		inside := map[Object]int{}
		for x := range Size {
			for y, s := range m[x] {
				counts[s.Object]++
				if s.Void {
					inside[s.Object]++
				}
				if s.Void != l.fixed[x][y].Void || (s.Object == Gate) != (l.fixed[x][y].Object == Gate) {
					t.Fatalf("fixed terrain changed at %d,%d", x, y)
				}
				if s.Object == BlackHole {
					s.Object = Empty
				}
				if s != off[x][y] {
					t.Fatal("black hole toggle changed other sectors")
				}
			}
		}

		stars, holes := counts[Star], counts[BlackHole]
		seenStars[stars] = true
		seenHoles[holes] = true
		if counts[Gate] != 9 || counts[FederationBase] != 10 || counts[EmpireBase] != 10 || counts[Planet] != 60 || inside[Planet] >= 60 || (len(l.inside) > 0 && (inside[Planet] < 1 || inside[Star] < 1)) || stars < 100 || stars > 350 || stars%5 != 0 || holes < 10 || holes > 50 {
			t.Fatalf("seed %d: counts %v, Void %v", seed, counts, inside)
		}
	}
	if len(seenStars) < 2 || len(seenHoles) < 2 {
		t.Fatal("counts never varied")
	}
}

func TestInvalidLayout(t *testing.T) {
	for _, replacement := range []string{"[75, 11]", "[37, 11]", "[-1, 11]"} {
		if _, err := Parse(strings.Replace(config.GalaxyYAML, "[11, 11]", replacement, 1)); err == nil {
			t.Errorf("accepted %s", replacement)
		}
	}
}
