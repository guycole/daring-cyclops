// Package galaxy builds isolated, reproducible starting maps.
package galaxy

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"gopkg.in/yaml.v3"
)

const Size = 75

type Object uint8

const (
	Empty Object = iota
	Gate
	FederationBase
	EmpireBase
	Planet
	Star
	BlackHole
)

type Sector struct {
	Object Object
	Void   bool
}

// Map is indexed by [x][y], with (0,0) at the lower left.
type Map [Size][Size]Sector
type countRange struct{ Min, Max, Step int }

func (c countRange) valid() bool {
	return c.Min > 0 && c.Min <= c.Max && c.Max <= Size*Size && c.Step > 0 && (c.Max-c.Min)%c.Step == 0
}
func (c countRange) draw(r *rand.Rand) int {
	return c.Min + c.Step*r.IntN((c.Max-c.Min)/c.Step+1)
}

type counts struct {
	Bases   int `yaml:"bases_per_side"`
	Planets int `yaml:"neutral_planets"`
	Stars   countRange
	Holes   countRange `yaml:"black_holes"`
}
type point [2]int
type Layout struct {
	fixed           Map
	inside, outside []point
	counts          counts
}

func Parse(data string) (*Layout, error) {
	var cfg struct {
		Width, Height int
		Stargates     []point
		Void          []struct {
			Y   int
			Min int `yaml:"x_min"`
			Max int `yaml:"x_max"`
		}
		Generation counts
	}
	decoder := yaml.NewDecoder(strings.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, err
	}
	if cfg.Width != Size || cfg.Height != Size {
		return nil, fmt.Errorf("expected %d by %d galaxy", Size, Size)
	}
	l := &Layout{counts: cfg.Generation}
	for _, p := range cfg.Stargates {
		x, y := p[0], p[1]
		if x < 0 || x >= Size || y < 0 || y >= Size || l.fixed[x][y].Object != Empty {
			return nil, fmt.Errorf("invalid or duplicate gate %v", p)
		}
		l.fixed[x][y].Object = Gate
	}
	for _, span := range cfg.Void {
		if span.Y < 0 || span.Y >= Size || span.Min < 0 || span.Min > span.Max || span.Max >= Size {
			return nil, fmt.Errorf("invalid Void span %+v", span)
		}
		for x := span.Min; x <= span.Max; x++ {
			if l.fixed[x][span.Y].Void {
				return nil, fmt.Errorf("overlapping Void at (%d,%d)", x, span.Y)
			}
			l.fixed[x][span.Y].Void = true
		}
	}
	for x := range Size {
		for y, s := range l.fixed[x] {
			if s.Object == Gate {
				continue
			}
			if s.Void {
				l.inside = append(l.inside, point{x, y})
			} else {
				l.outside = append(l.outside, point{x, y})
			}
		}
	}
	c := l.counts
	if !c.Stars.valid() || !c.Holes.valid() || c.Bases < 1 || c.Bases > Size*Size || c.Planets < 2 || c.Planets > Size*Size ||
		(len(cfg.Void) > 0 && len(l.inside) < 2) || len(l.outside) < 1 || 2*c.Bases+c.Planets+c.Stars.Max+c.Holes.Max > len(l.inside)+len(l.outside) {
		return nil, fmt.Errorf("invalid generation counts or insufficient available sectors")
	}
	return l, nil
}

// Generate samples without replacement. Draw black holes last so toggling
// them leaves all other objects unchanged for a given seed.
func (l *Layout) Generate(seed uint64, blackHoles bool) *Map {
	r := rand.New(rand.NewPCG(seed, 0))
	m := l.fixed
	free := make([]point, 0, len(l.inside)+len(l.outside))
	free = append(free, l.inside...)
	free = append(free, l.outside...)
	place := func(start, end int, obj Object) {
		i := start + r.IntN(end-start)
		p := free[i]
		m[p[0]][p[1]].Object = obj
		free[i], free[start] = free[start], free[i]
	}
	next := 0
	planets, reservedStars := l.counts.Planets, 0
	if len(l.inside) > 0 {
		// Reserve two Void sectors and one accessible planet before mixing pools.
		place(0, len(l.inside), Planet)
		place(1, len(l.inside), Star)
		place(len(l.inside), len(free), Planet)
		free[2], free[len(l.inside)] = free[len(l.inside)], free[2]
		next = 3
		planets -= 2
		reservedStars = 1
	}
	scatter := func(obj Object, n int) {
		for range n {
			place(next, len(free), obj)
			next++
		}
	}
	scatter(FederationBase, l.counts.Bases)
	scatter(EmpireBase, l.counts.Bases)
	scatter(Planet, planets)
	scatter(Star, l.counts.Stars.draw(r)-reservedStars)
	if blackHoles {
		scatter(BlackHole, l.counts.Holes.draw(r))
	}
	return &m
}
