// Package galaxy builds isolated, reproducible starting maps.
package galaxy

import (
	"fmt"
	"io"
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
	Owner                      Object // Planet allegiance uses FederationBase, EmpireBase or Empty (neutral).
	Discovered                 bool
	Object                     Object
	Void                       bool
	Device                     bool
	Energy, Shields, Integrity int
	Builds                     int
	OwnershipRevision          uint64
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
	fixed                       Map
	inside, outside, approaches []point
	counts                      counts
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
	if decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("expected one galaxy document")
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
			if l.nearGate(x, y) {
				l.approaches = append(l.approaches, point{x, y})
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
		(len(cfg.Void) > 0 && len(l.inside) < 2) || len(l.outside) < 1 || c.Planets+c.Stars.Max > len(l.inside)+len(l.outside) ||
		2*c.Bases+c.Planets+c.Stars.Max+c.Holes.Max > len(l.inside)+len(l.outside)+len(l.approaches) {
		return nil, fmt.Errorf("invalid generation counts or insufficient available sectors")
	}
	return l, nil
}

func (l *Layout) nearGate(x, y int) bool {
	for i := max(0, x-1); i <= min(Size-1, x+1); i++ {
		for j := max(0, y-1); j <= min(Size-1, y+1); j++ {
			if l.fixed[i][j].Object == Gate {
				return true
			}
		}
	}
	return false
}

func (l *Layout) PlanetCount() int  { return l.counts.Planets }
func (l *Layout) BasesPerSide() int { return l.counts.Bases }

// Generate samples without replacement. Place restricted objects before
// adding the gate approaches to the pool. Draw optional holes last.
func (l *Layout) Generate(seed uint64, blackHoles bool) *Map {
	r := rand.New(rand.NewPCG(seed, 0))
	m := l.fixed
	inside := append([]point(nil), l.inside...)
	outside := append([]point(nil), l.outside...)
	place := func(pool *[]point, obj Object) {
		a := *pool
		i := r.IntN(len(a))
		p := a[i]
		m[p[0]][p[1]].Object = obj
		a[i] = a[len(a)-1]
		*pool = a[:len(a)-1]
	}
	planets, stars := l.counts.Planets, l.counts.Stars.draw(r)
	if len(inside) > 0 {
		place(&inside, Planet)
		place(&inside, Star)
		place(&outside, Planet)
		planets -= 2
		stars--
	}
	free := append(outside, inside...)
	for range planets {
		place(&free, Planet)
	}
	for range stars {
		place(&free, Star)
	}
	free = append(free, l.approaches...)
	for range l.counts.Bases {
		place(&free, FederationBase)
		place(&free, EmpireBase)
	}
	if blackHoles {
		for range l.counts.Holes.draw(r) {
			place(&free, BlackHole)
		}
	}
	return &m
}

// PlaceDevices uses an independent seeded stream. The first device must
// be reachable by a ship that cannot yet enter the Void.
func (m *Map) PlaceDevices(seed uint64, count int) error {
	var normal, hidden []*Sector
	for x := range m {
		for y := range m[x] {
			s := &m[x][y]
			if s.Object != Planet || s.Device {
				continue
			}
			if s.Void {
				hidden = append(hidden, s)
			} else {
				normal = append(normal, s)
			}
		}
	}
	if count < 1 || len(normal) == 0 || count > len(normal)+len(hidden) {
		return fmt.Errorf("cannot place %d devices", count)
	}
	r := rand.New(rand.NewPCG(seed, 1))
	first := r.IntN(len(normal))
	normal[first], normal[0] = normal[0], normal[first]
	all := append(normal, hidden...)
	for i := range count {
		if i > 0 {
			j := i + r.IntN(len(all)-i)
			all[i], all[j] = all[j], all[i]
		}
		all[i].Device = true
	}
	return nil
}
