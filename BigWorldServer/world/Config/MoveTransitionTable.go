package config

import (
	"fmt"
	"os"

	pb "bigworld/common/pb"
)

type TransitionRow struct {
	Policies     map[string]pb.EventPolicy
	TargetEvents []string
}

type MoveTransitionTable struct {
	Global       map[string]TransitionRow
	LowerBody    map[pb.MoveState]TransitionRow
	UpperBody    map[string]TransitionRow
	blocksTravel map[pb.MoveState]bool
}

var moveTransitionTable = &MoveTransitionTable{}

func MoveTransitions() *MoveTransitionTable { return moveTransitionTable }

func (t *MoveTransitionTable) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	msg := pb.GetRootAsTransitionTableMsg(data, 0)
	t.Global = make(map[string]TransitionRow)
	t.LowerBody = make(map[pb.MoveState]TransitionRow)
	t.UpperBody = make(map[string]TransitionRow)
	t.blocksTravel = make(map[pb.MoveState]bool)
	var e pb.TransitionEntry
	for i := 0; i < msg.EntriesLength(); i++ {
		if !msg.Entries(&e, i) {
			return fmt.Errorf("missing transition row %d", i)
		}
		name := string(e.Source())
		row := TransitionRow{Policies: map[string]pb.EventPolicy{
			"Walk": e.Walk(), "Run": e.Run(), "Sprint": e.Sprint(), "Jump": e.Jump(),
			"Dash": e.Dash(), "Roll": e.Roll(), "StopLight": e.StopLight(), "StopMed": e.StopMed(),
			"StopHard": e.StopHard(), "Halt": e.Halt(), "DirChange": e.DirChange(),
			"Equip": e.Equip(), "EquipDone": e.EquipDone(), "Unequip": e.Unequip(), "UnequipDone": e.UnequipDone(),
		}}
		for j := 0; j < e.TargetEventsLength(); j++ {
			row.TargetEvents = append(row.TargetEvents, string(e.TargetEvents(j)))
		}
		switch string(e.Layer()) {
		case "Global":
			if _, ok := t.Global[name]; ok {
				return fmt.Errorf("duplicate global phase %q", name)
			}
			t.Global[name] = row
		case "LowerBody":
			state, ok := StateNameToMoveState(name)
			if !ok {
				return fmt.Errorf("unknown lower body state %q", name)
			}
			if _, ok := t.LowerBody[state]; ok {
				return fmt.Errorf("duplicate lower body state %q", name)
			}
			t.LowerBody[state] = row
			t.blocksTravel[state] = e.BlocksTravel()
		case "UpperBody":
			if _, ok := t.UpperBody[name]; ok {
				return fmt.Errorf("duplicate upper body state %q", name)
			}
			t.UpperBody[name] = row
		default:
			return fmt.Errorf("unknown transition layer %q", e.Layer())
		}
	}
	if !t.Loaded() {
		return fmt.Errorf("missing state layer in transition table")
	}
	return nil
}

func (t *MoveTransitionTable) Loaded() bool {
	return len(t.Global) > 0 && len(t.LowerBody) > 0 && len(t.UpperBody) > 0
}

func (t *MoveTransitionTable) BlocksTravel(from pb.MoveState) bool {
	return t.blocksTravel[from]
}
