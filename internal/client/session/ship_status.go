package session

import (
	"context"
	"fmt"
	"io"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

var deviceNames = map[string]pb.SubsystemReport_Device{
	"W": pb.SubsystemReport_WARP_ENGINES, "I": pb.SubsystemReport_IMPULSE_ENGINES,
	"T": pb.SubsystemReport_TORPEDO_TUBES, "PH": pb.SubsystemReport_PHASER_CONTROL,
	"SH": pb.SubsystemReport_DEFLECTOR_SHIELDS, "C": pb.SubsystemReport_COMPUTER,
	"L": pb.SubsystemReport_LIFE_SUPPORT, "RA": pb.SubsystemReport_SUBSPACE_RADIO,
	"TR": pb.SubsystemReport_TRACTOR_BEAM, "S": pb.SubsystemReport_SENSORS,
}

func RunShipStatus(ctx context.Context, cfg clientcfg.Config, id, player, command string, args []string, out io.Writer) error {
	damage := command == "damage" || command == "damages" || command == "da"
	fields := map[string]bool{}
	for _, arg := range args {
		key := strings.ToUpper(strings.ReplaceAll(arg, "-", "_"))
		if damage {
			if d, ok := deviceNames[key]; ok {
				key = d.String()
			}
			if pb.SubsystemReport_Device_value[key] == 0 {
				return fmt.Errorf("unknown device %q", arg)
			}
		} else {
			switch key {
			case "CONDITION", "C":
				key = "C"
			case "LOCATION", "L":
				key = "L"
			case "ENERGY", "E":
				key = "E"
			case "DAMAGE", "D":
				key = "D"
			case "SHIELDS", "SH":
				key = "SH"
			case "TORPEDOES", "T":
				key = "T"
			case "RADIO", "R":
				key = "R"
			default:
				return fmt.Errorf("unknown status field %q", arg)
			}
		}
		fields[key] = true
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	r, err := pb.NewSessionServiceClient(conn).GetShipStatus(rpcCtx, &pb.GetShipStatusRequest{SessionId: id, PlayerName: player})
	if err != nil {
		return fmt.Errorf("ship report: %w", err)
	}
	if r.Position == nil || r.Energy == nil || r.Shields.GetCapacity() <= 0 || r.Torpedoes == nil || r.LifeSupportReserve == nil || len(r.Subsystems) != len(deviceNames) {
		return fmt.Errorf("incomplete ship report")
	}
	_, err = io.WriteString(out, formatShip(r, damage, fields))
	return err
}

func amounts(s *pb.ShipStore) string { return fmt.Sprintf("%d/%d", s.Current, s.Capacity) }

func formatShip(r *pb.GetShipStatusResponse, damage bool, fields map[string]bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Stardate %d  %s  %s  %s\n", r.Tick, r.ShipName, r.Profile, strings.TrimPrefix(r.Side.String(), "SIDE_"))
	show := func(key string) bool { return !damage && (len(fields) == 0 || fields[key]) }
	if show("C") {
		var state []string
		if r.Docked {
			state = append(state, "Docked")
		}
		if r.Disabled {
			state = append(state, "Disabled")
		}
		if r.RedAlert {
			state = append(state, "Red alert")
		}
		if r.YellowAlert {
			state = append(state, "Yellow alert")
		}
		if !r.RedAlert && !r.YellowAlert && !r.Disabled {
			state = append(state, "Green")
		}
		if r.AcheronDevice {
			state = append(state, "Acheron device")
		}
		if r.Cloaked {
			state = append(state, "Cloaked")
		}
		fmt.Fprintf(&b, "Condition: %s\n", strings.Join(state, ", "))
	}
	if show("L") {
		fmt.Fprintf(&b, "Location: (%d, %d)\n", r.Position.X, r.Position.Y)
	}
	if show("E") {
		fmt.Fprintf(&b, "Energy: %s\n", amounts(r.Energy))
	}
	if show("D") {
		fmt.Fprintf(&b, "Hull damage: %d/%d\n", r.HullDamage, r.HullCapacity)
	}
	if show("SH") {
		state := "down"
		if r.ShieldsRaised {
			state = "up"
		}
		fmt.Fprintf(&b, "Shields: %s (%.1f%%), %s, %.1f%% effective\n", amounts(r.Shields), 100*float64(r.Shields.Current)/float64(r.Shields.Capacity), state, 100*r.EffectiveShieldFraction)
	}
	if show("T") {
		fmt.Fprintf(&b, "Torpedoes: %s\n", amounts(r.Torpedoes))
		if r.Mines != nil {
			fmt.Fprintf(&b, "Mines: %s\n", amounts(r.Mines))
		}
		if r.ReserveTorpedoes != nil && r.ReserveMines != nil {
			fmt.Fprintf(&b, "Fleet reserves: %s torpedoes, %s mines\n", amounts(r.ReserveTorpedoes), amounts(r.ReserveMines))
		}
	}
	if show("R") {
		state := "off"
		if r.RadioEnabled {
			state = "on"
		}
		fmt.Fprintf(&b, "Radio: %s\n", state)
	}
	if !damage {
		if len(fields) > 0 {
			return b.String()
		}
		fmt.Fprintf(&b, "Range (sectors): warp %d, sensors %d\nLife support reserve: %s ticks\n", r.WarpRange, r.SensorRange, amounts(r.LifeSupportReserve))
		if r.LifeSupportCountdown != nil {
			fmt.Fprintf(&b, "Emergency life support: %d ticks remaining\n", *r.LifeSupportCountdown)
		}
	}
	fmt.Fprintf(&b, "\nSubsystems (critical at %d)\n%-20s %6s  %-12s %s\n", r.CriticalDamage, "Device", "Damage", "Condition", "Reliability")
	for _, d := range r.Subsystems {
		if len(fields) > 0 && !fields[d.Device.String()] {
			continue
		}
		fmt.Fprintf(&b, "%-20s %6d  %-12s %6.1f%%\n", strings.ReplaceAll(d.Device.String(), "_", " "), d.Damage, d.Condition, 100*d.Reliability)
	}
	return b.String()
}
