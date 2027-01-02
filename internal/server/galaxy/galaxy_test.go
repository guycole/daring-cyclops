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
		{"with gate", "[{y: 37, x_min: 35, x_max: 39}]", 5},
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
			if n > 0 && (!((m[35][37].Object == Planet && m[39][37].Object == Star) || (m[39][37].Object == Planet && m[35][37].Object == Star)) || !m[37][37].Void) {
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
	if len(l.inside)+len(l.outside)+len(l.approaches) != Size*Size-9 {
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
				if (s.Object == Planet || s.Object == Star) && l.nearGate(x, y) {
					t.Fatalf("seed %d: gate approach blocked at %d,%d", seed, x, y)
				}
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

func TestVoidCoordinateBoundaries(t *testing.T) {
	layout, err := Parse(strings.Replace(config.GalaxyYAML, "void: []", "void: [{y: 0, x_min: 73, x_max: 74}, {y: 74, x_min: 0, x_max: 1}]", 1))
	if err != nil {
		t.Fatal(err)
	}
	m := layout.Generate(42, true)
	for x := range Size {
		for y := range Size {
			want := (y == 0 && x >= 73) || (y == 74 && x <= 1)
			if m[x][y].Void != want {
				t.Fatalf("Void at (%d,%d) = %t, want %t", x, y, m[x][y].Void, want)
			}
		}
	}
}

func TestRejectInvalidGalaxySettings(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"overlapping spans", "void: []", "void: [{y: 1, x_min: 2, x_max: 4}, {y: 1, x_min: 4, x_max: 6}]"},
		{"reversed span", "void: []", "void: [{y: 1, x_min: 4, x_max: 2}]"},
		{"outside galaxy", "void: []", "void: [{y: 75, x_min: 2, x_max: 4}]"},
		{"insufficient void space", "void: []", "void: [{y: 11, x_min: 11, x_max: 12}]"},
		{"zero step", "step: 5", "step: 0"},
		{"unreachable maximum", "step: 5", "step: 3"},
		{"insufficient space", "bases_per_side: 10", "bases_per_side: 2800"},
		{"unknown key", "width: 75", "width: 75\nwidht: 75"},
		{"duplicate key", "width: 75", "width: 75\nwidth: 75"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := strings.Replace(config.GalaxyYAML, tc.from, tc.to, 1)
			if data == config.GalaxyYAML {
				t.Fatalf("missing test fixture key %q", tc.from)
			}
			if _, err := Parse(data); err == nil {
				t.Fatal("accepted invalid layout")
			}
		})
	}
}

func TestDevicePlacement(t *testing.T) {
	layout, err := Parse(strings.Replace(config.GalaxyYAML, "void: []", "void: [{y: 0, x_min: 0, x_max: 74}]", 1))
	if err != nil {
		t.Fatal(err)
	}
	a, b := layout.Generate(45, false), layout.Generate(45, false)
	for _, m := range []*Map{a, b} {
		if err := m.PlaceDevices(45, 2); err != nil {
			t.Fatal(err)
		}
		count, accessible := 0, 0
		for x := range m {
			for _, s := range m[x] {
				if !s.Device {
					continue
				}
				if s.Object != Planet {
					t.Fatal("device outside planet")
				}
				count++
				if !s.Void {
					accessible++
				}
			}
		}
		if count != 2 || accessible == 0 {
			t.Fatal(count, accessible)
		}
	}
	if *a != *b {
		t.Fatal("device placement not reproducible")
	}
}
