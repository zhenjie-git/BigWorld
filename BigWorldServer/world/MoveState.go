package main

import (
	pb "bigworld/common/pb"
	"bigworld/world/Config"
	"math"
)

type MoveStateClass interface {
	Tick(s *StateComponent, nowMs int64) MoveCommand
	PostTick(s *StateComponent, nowMs int64, result MoveResult)
}

func MoveStateClassFor(s pb.MoveState) MoveStateClass {
	switch s {
	case pb.MoveState_MOVE_WALK:
		return walkState
	case pb.MoveState_MOVE_RUN:
		return runState
	case pb.MoveState_MOVE_SPRINT:
		return sprintState
	case pb.MoveState_MOVE_DASH:
		return dashState
	case pb.MoveState_MOVE_ROLL:
		return rollState
	case pb.MoveState_MOVE_STOP_LIGHT, pb.MoveState_MOVE_STOP_MED, pb.MoveState_MOVE_STOP_HARD:
		return stopState
	case pb.MoveState_MOVE_JUMP_UP, pb.MoveState_MOVE_JUMP_DOWN:
		return jumpState
	case pb.MoveState_MOVE_FALL:
		return fallState
	}
	return nil
}

var (
	walkState   MoveStateClass = CyclicState{}
	runState    MoveStateClass = CyclicState{}
	sprintState MoveStateClass = SprintStateClass{}
	rollState   MoveStateClass = OneShotGroundedState{}
	dashState   MoveStateClass = OneShotGroundedState{}
	stopState   MoveStateClass = OneShotGroundedState{}
	jumpState   MoveStateClass = JumpStateClass{}
	fallState   MoveStateClass = FallStateClass{}
)

func (s *LowerBodyLayer) ElapsedSeconds(nowMs int64) float64 {
	return math.Max(0, float64(nowMs-s.StateStartMs)/1000.0)
}

func (s *LowerBodyLayer) OneShot(mode MoveMode, nowMs int64) MoveCommand {
	entry, _ := config.StateConfig().StateEntry(s.State)
	norm := math.Min(1, s.ElapsedSeconds(nowMs)/entry.Duration)
	cmd := MoveCommand{Mode: mode, Entry: entry, From: s.CurveNorm, To: norm}
	s.CurveNorm = norm
	return cmd
}

type CyclicState struct{}

func (CyclicState) Tick(s *StateComponent, nowMs int64) MoveCommand {
	entry, _ := config.StateConfig().StateEntry(s.lower.State)
	norm := math.Mod(s.lower.ElapsedSeconds(nowMs)/entry.Duration, 1)
	cmd := MoveCommand{Mode: moveGround, Entry: entry, From: s.lower.CurveNorm, To: norm}
	if norm < s.lower.CurveNorm {
		cmd.To++
	}
	s.lower.CurveNorm = norm
	return cmd
}

func (CyclicState) PostTick(s *StateComponent, nowMs int64, result MoveResult) {
	if result == moveLedged {
		s.SetMoveState(pb.MoveState_MOVE_FALL, nowMs)
	}
}

type SprintStateClass struct{ CyclicState }

func (st SprintStateClass) Tick(s *StateComponent, nowMs int64) MoveCommand {
	if s.lower.ElapsedSeconds(nowMs) >= config.PlayerConfig().SprintToRunTime() {
		s.SetMoveState(pb.MoveState_MOVE_RUN, nowMs)
		return MoveCommand{}
	}
	return st.CyclicState.Tick(s, nowMs)
}

type OneShotGroundedState struct{}

func (OneShotGroundedState) Tick(s *StateComponent, nowMs int64) MoveCommand {
	return s.lower.OneShot(moveGround, nowMs)
}

func (OneShotGroundedState) PostTick(s *StateComponent, nowMs int64, result MoveResult) {
	if result == moveLedged {
		s.SetMoveState(pb.MoveState_MOVE_FALL, nowMs)
	} else if s.lower.CurveNorm >= 1 {
		s.SetMoveState(pb.MoveState_MOVE_IDLE, nowMs)
	}
}

type JumpStateClass struct{}

func (JumpStateClass) Tick(s *StateComponent, nowMs int64) MoveCommand {
	if s.lower.State == pb.MoveState_MOVE_JUMP_UP {
		return s.lower.OneShot(moveJumpUp, nowMs)
	}
	cmd := s.lower.OneShot(moveJumpDown, nowMs)
	if cmd.To < cmd.From {
		s.SetMoveState(pb.MoveState_MOVE_FALL, nowMs)
		return MoveCommand{}
	}
	return cmd
}

func (JumpStateClass) PostTick(s *StateComponent, nowMs int64, result MoveResult) {
	if s.lower.State == pb.MoveState_MOVE_JUMP_UP {
		if result == moveCeiling || s.lower.CurveNorm >= 1 {
			s.SetMoveState(pb.MoveState_MOVE_JUMP_DOWN, nowMs)
		}
	} else if result == moveLanded {
		s.SetMoveState(pb.MoveState_MOVE_IDLE, nowMs)
	} else if s.lower.CurveNorm >= 1 {
		s.SetMoveState(pb.MoveState_MOVE_FALL, nowMs)
	}
}

type FallStateClass struct{}

func (FallStateClass) Tick(s *StateComponent, nowMs int64) MoveCommand {
	return MoveCommand{Mode: moveFall}
}

func (FallStateClass) PostTick(s *StateComponent, nowMs int64, result MoveResult) {
	if result == moveLanded {
		s.SetMoveState(pb.MoveState_MOVE_IDLE, nowMs)
	}
}
