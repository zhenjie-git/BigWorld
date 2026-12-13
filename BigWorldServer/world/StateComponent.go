package main

import (
	"fmt"
	"log"
	"sort"
	"strings"

	pb "bigworld/common/pb"
	"bigworld/world/Config"
)

type StateComponent struct {
	owner *Character
	world *WorldServer

	global GlobalLayer
	lower  LowerBodyLayer
	upper  UpperBodyLayer
}

func newStateComponent(owner *Character, world *WorldServer, phase EntityPhase) StateComponent {
	return StateComponent{owner: owner, world: world, global: GlobalLayer{Phase: phase}}
}

type StateSnapshot struct {
	State        pb.MoveState
	CurveNorm    float64
	StateStartMs int64
	upper        UpperBodyLayer
}

func (s *StateComponent) InitTimeline(startMs int64) {
	s.lower.StateStartMs = startMs
}

func (s *StateComponent) CaptureSnapshot() StateSnapshot {
	return StateSnapshot{
		State:        s.lower.State,
		CurveNorm:    s.lower.CurveNorm,
		StateStartMs: s.lower.StateStartMs,
		upper:        s.upper,
	}
}

func (s *StateComponent) RestoreSnapshot(snapshot StateSnapshot) {
	s.RestoreMoveState(snapshot.State, snapshot.StateStartMs, snapshot.CurveNorm)
	s.upper = snapshot.upper
}

type GlobalLayer struct {
	Phase          EntityPhase
	PhaseUntilMs   int64
	PhaseStartTick int64
}

type LowerBodyLayer struct {
	State        pb.MoveState
	CurveNorm    float64
	StateStartMs int64
}

type UpperBodyState uint8

const (
	UpperBodyEmpty UpperBodyState = iota
	UpperBodyEquip
	UpperBodyHold
	UpperBodyUnequip
)

type UpperBodyLayer struct {
	CurrentState UpperBodyState
	StateStartMs int64
}

func (u *UpperBodyLayer) SetState(state UpperBodyState, nowMs int64) {
	if u.CurrentState == state {
		return
	}
	u.CurrentState = state
	u.StateStartMs = nowMs
}

type EntityPhase uint8

const (
	PhaseActive EntityPhase = iota
	PhaseTeleportFrozen
	PhaseZoneHandoff
	PhaseWorldHandoff
	PhaseArriving
	PhaseArrivingFrozen
)

var phaseNames = [...]string{
	PhaseActive:         "Active",
	PhaseTeleportFrozen: "TeleportFrozen",
	PhaseZoneHandoff:    "ZoneHandoff",
	PhaseWorldHandoff:   "WorldHandoff",
	PhaseArriving:       "Arriving",
	PhaseArrivingFrozen: "ArrivingFrozen",
}

type PhaseDef struct {
	acceptsMoveInput bool
	simulates        bool
	sendsMoveRsp     bool
	canStartTravel   bool
	savesToDb        bool
	forcesMoveIdle   bool
}

func (p EntityPhase) def() PhaseDef {
	d, ok := config.Phases().Def(phaseNames[p])
	if !ok {
		log.Panicf("phase %s missing from config", phaseNames[p])
	}
	return PhaseDef{
		acceptsMoveInput: d.AcceptsMoveInput,
		simulates:        d.Simulates,
		sendsMoveRsp:     d.SendsMoveRsp,
		canStartTravel:   d.CanStartTravel,
		savesToDb:        d.SavesToDb,
		forcesMoveIdle:   d.ForcesMoveIdle,
	}
}

func (s *StateComponent) AcceptsMoveInput() bool { return s.global.Phase.def().acceptsMoveInput }
func (s *StateComponent) Simulates() bool        { return s.global.Phase.def().simulates }
func (s *StateComponent) SendsMoveRsp() bool     { return s.global.Phase.def().sendsMoveRsp }
func (s *StateComponent) CanStartTravel() bool   { return s.global.Phase.def().canStartTravel }
func (s *StateComponent) SavesToDb() bool        { return s.global.Phase.def().savesToDb }

func (s *StateComponent) CanCrossZone() bool {
	return s.CanStartTravel() && !config.MoveTransitions().BlocksTravel(s.lower.State)
}

func (g *GlobalLayer) phaseTransitionAllowed(to EntityPhase) bool {
	return config.Phases().Allows(phaseNames[g.Phase], phaseNames[to])
}

func validatePhaseConfig() {
	rows := make(map[string]bool, len(phaseNames))
	for _, name := range config.Phases().Names() {
		rows[name] = true
	}
	for _, name := range phaseNames {
		if !rows[name] {
			log.Fatalf("phase table missing phase row: %s", name)
		}
		delete(rows, name)
	}
	for name := range rows {
		log.Fatalf("phase table has unknown phase row: %s", name)
	}
}

func (s *StateComponent) applyPhase(p EntityPhase) {
	if s.global.Phase == p {
		return
	}
	if !s.global.phaseTransitionAllowed(p) {
		log.Panicf("[world %s] illegal phase transition %s -> %s player=%d", s.world.ServerID, phaseNames[s.global.Phase], phaseNames[p], s.owner.PlayerID)
	}
	s.global.Phase = p
	s.owner.TransferID = ""
	s.global.PhaseStartTick = 0
	s.global.PhaseUntilMs = 0
	if p.def().forcesMoveIdle {
		s.resetMovement()
	}
}

func (s *StateComponent) resetMovement() {
	e := s.owner
	s.lower.State = pb.MoveState_MOVE_IDLE
	e.MoveDirX = 0
	e.MoveDirZ = 0
	s.lower.CurveNorm = 0
	e.FallVelY = 0
	e.Airborne = false
	e.Inputs = nil
	e.InputSeq = 0
	e.MoveComponent.InitEntityTimeline()
}

func (s *StateComponent) beginTeleportFreeze(untilMs int64) {
	s.applyPhase(PhaseTeleportFrozen)
	s.global.PhaseStartTick = s.world.NowTick()
	s.global.PhaseUntilMs = untilMs
}

func (s *StateComponent) clearExpiredTeleportFreeze(nowMs int64) {
	if s.global.Phase == PhaseTeleportFrozen && nowMs >= s.global.PhaseUntilMs {
		s.applyPhase(PhaseActive)
	}
}

func (s *StateComponent) prepareMoveInput(tick int64) bool {
	if s.global.Phase != PhaseTeleportFrozen {
		return s.AcceptsMoveInput()
	}
	if tick <= s.global.PhaseStartTick {
		return false
	}
	s.applyPhase(PhaseActive)
	return true
}

type MoveEvent uint8

const (
	MoveEventWalk MoveEvent = iota
	MoveEventRun
	MoveEventSprint
	MoveEventJump
	MoveEventDash
	MoveEventRoll
	MoveEventStopLight
	MoveEventStopMed
	MoveEventStopHard
	MoveEventHalt
	MoveEventDirChange
	MoveEventEquip
	MoveEventEquipDone
	MoveEventUnequip
	MoveEventUnequipDone
	MoveEventCount
)

var moveEventNames = [MoveEventCount]string{
	"Walk", "Run", "Sprint", "Jump", "Dash", "Roll",
	"StopLight", "StopMed", "StopHard", "Halt", "DirChange",
	"Equip", "EquipDone", "Unequip", "UnequipDone",
}

var upperBodyNames = [...]string{
	UpperBodyEmpty: "Empty", UpperBodyEquip: "Equip", UpperBodyHold: "Hold", UpperBodyUnequip: "Unequip",
}

type PolicyRow [MoveEventCount]pb.EventPolicy

type MovePolicyTable struct {
	Global       [len(phaseNames)]PolicyRow
	LowerBody    map[pb.MoveState]PolicyRow
	UpperBody    [len(upperBodyNames)]PolicyRow
	LowerTargets map[MoveEvent]pb.MoveState
	UpperTargets map[MoveEvent]UpperBodyState
	TargetEvents map[pb.MoveState]MoveEvent
}

func buildMovePolicy(serverID string) MovePolicyTable {
	table := config.MoveTransitions()
	var policy MovePolicyTable
	policy.LowerBody = make(map[pb.MoveState]PolicyRow)
	policy.LowerTargets = make(map[MoveEvent]pb.MoveState)
	policy.UpperTargets = make(map[MoveEvent]UpperBodyState)
	policy.TargetEvents = make(map[pb.MoveState]MoveEvent)
	events := make(map[string]MoveEvent)
	for ev, name := range moveEventNames {
		events[name] = MoveEvent(ev)
	}
	read := func(name string, source config.TransitionRow) PolicyRow {
		var row PolicyRow
		for ev, key := range moveEventNames {
			p, ok := source.Policies[key]
			if !ok || p > pb.EventPolicyInterrupt {
				log.Fatalf("[world %s] invalid policy %s.%s", serverID, name, key)
			}
			row[ev] = p
		}
		return row
	}
	if len(table.Global) != len(phaseNames) || len(table.UpperBody) != len(upperBodyNames) {
		log.Fatal("global or upper body state rows do not match registered states")
	}
	for i, name := range phaseNames {
		source := table.Global[name]
		policy.Global[i] = read(name, source)
		if len(source.TargetEvents) > 0 {
			log.Fatalf("ordinary events cannot target phase %s", name)
		}
	}
	for i, name := range upperBodyNames {
		source := table.UpperBody[name]
		policy.UpperBody[i] = read(name, source)
		for _, key := range source.TargetEvents {
			ev, ok := events[key]
			if _, dup := policy.UpperTargets[ev]; !ok || dup {
				log.Fatalf("invalid upper body target %q", key)
			}
			policy.UpperTargets[ev] = UpperBodyState(i)
		}
	}
	for id, name := range pb.MoveState_name {
		state := pb.MoveState(id)
		source := table.LowerBody[state]
		policy.LowerBody[state] = read(name, source)
		for _, key := range source.TargetEvents {
			ev, ok := events[key]
			if _, dup := policy.LowerTargets[ev]; !ok || dup {
				log.Fatalf("invalid lower body target %q", key)
			}
			policy.LowerTargets[ev] = state
			if ev <= MoveEventHalt {
				if _, dup := policy.TargetEvents[state]; dup {
					log.Fatalf("ambiguous movement request %s", name)
				}
				policy.TargetEvents[state] = ev
			}
		}
	}
	for ev := MoveEvent(0); ev < MoveEventCount; ev++ {
		for _, row := range policy.Global {
			if row[ev] == pb.EventPolicyInterrupt {
				log.Fatalf("movement cannot change global phase: %s", moveEventNames[ev])
			}
		}
		for _, row := range policy.LowerBody {
			if _, ok := policy.LowerTargets[ev]; !ok && (row[ev] == pb.EventPolicyInterrupt || ev <= MoveEventHalt) {
				log.Fatalf("missing lower body target %s", moveEventNames[ev])
			}
		}
		for _, row := range policy.UpperBody {
			if _, ok := policy.UpperTargets[ev]; !ok && row[ev] == pb.EventPolicyInterrupt {
				log.Fatalf("missing upper body target %s", moveEventNames[ev])
			}
		}
	}
	return policy
}

func logMovePolicy(serverID string, policy MovePolicyTable) {
	states := make([]int32, 0, len(pb.MoveState_name))
	for state := range pb.MoveState_name {
		states = append(states, state)
	}
	sort.Slice(states, func(i, j int) bool { return states[i] < states[j] })
	for _, state := range states {
		row := policy.LowerBody[pb.MoveState(state)]
		cells := make([]string, 0, MoveEventCount)
		for ev := MoveEvent(0); ev < MoveEventCount; ev++ {
			cells = append(cells, fmt.Sprintf("%s=%d", moveEventNames[ev], row[ev]))
		}
		log.Printf("[world %s] move policy %-14s %s", serverID, pb.MoveState_name[state], strings.Join(cells, " "))
	}
}

func IsAirborneState(s pb.MoveState) bool {
	return s == pb.MoveState_MOVE_JUMP_UP ||
		s == pb.MoveState_MOVE_JUMP_DOWN ||
		s == pb.MoveState_MOVE_FALL
}

func (s *StateComponent) Tick(tick int64) MoveCommand {
	if cl := MoveStateClassFor(s.lower.State); cl != nil {
		return cl.Tick(s, s.world.TickToMs(tick+1))
	}
	return MoveCommand{}
}

func (s *StateComponent) PostTick(tick int64, result MoveResult) {
	if cl := MoveStateClassFor(s.lower.State); cl != nil {
		cl.PostTick(s, s.world.TickToMs(tick+1), result)
	}
}

func (s *StateComponent) RestoreMoveState(state pb.MoveState, startMs int64, curveNorm float64) {
	s.lower.State = state
	s.lower.StateStartMs = startMs
	s.lower.CurveNorm = curveNorm
}

func (s *StateComponent) SetMoveState(state pb.MoveState, nowMs int64) {
	s.RestoreMoveState(state, nowMs, 0)
	if state == pb.MoveState_MOVE_FALL {
		s.owner.FallVelY = 0
	}
}

func (s *StateComponent) ApplyMoveInputToEntity(in MoveInput) (bool, string) {
	var ev MoveEvent
	switch in.Kind {
	case moveInputStart:
		var ok bool
		ev, ok = s.world.movePolicy.TargetEvents[in.State]
		if !ok {
			return false, "非法状态转换"
		}
	case moveInputHalt:
		ev = MoveEventHalt
	case moveInputDirChange:
		ev = MoveEventDirChange
	default:
		return false, "非法状态转换"
	}
	if !s.ApplyEvent(ev, s.world.TickToMs(in.Tick)) {
		return false, "非法状态转换"
	}
	if in.Kind != moveInputHalt && (in.DirX != 0 || in.DirZ != 0) {
		s.owner.SetMoveDir(in.DirX, in.DirZ)
	}
	return true, ""
}

func (s *StateComponent) ApplyEvent(ev MoveEvent, nowMs int64) bool {
	if ev >= MoveEventCount || !s.AcceptsMoveInput() {
		return false
	}
	policy := &s.world.movePolicy
	global := policy.Global[s.global.Phase][ev]
	lowerRow, ok := policy.LowerBody[s.lower.State]
	if !ok || int(s.upper.CurrentState) >= len(policy.UpperBody) {
		return false
	}
	lower := lowerRow[ev]
	upper := policy.UpperBody[s.upper.CurrentState][ev]
	if global == pb.EventPolicyBlock || lower == pb.EventPolicyBlock || upper == pb.EventPolicyBlock {
		return false
	}
	if lower == pb.EventPolicyInterrupt && s.lower.State != policy.LowerTargets[ev] {
		s.SetMoveState(policy.LowerTargets[ev], nowMs)
	}
	if upper == pb.EventPolicyInterrupt {
		s.upper.SetState(policy.UpperTargets[ev], nowMs)
	}
	return true
}
