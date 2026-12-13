package main

import pb "bigworld/common/pb"

type InputComponent struct {
	owner    *Character
	InputSeq uint64
}

type MoveInputKind uint8

const (
	moveInputStart MoveInputKind = iota
	moveInputHalt
	moveInputDirChange
)

type MoveInput struct {
	Seq   uint64
	Tick  int64
	Kind  MoveInputKind
	State pb.MoveState
	DirX  float64
	DirZ  float64
}

func (c *InputComponent) ProcessMoveInput(in MoveInput) (bool, string, EntitySnapshot) {
	if !c.owner.StateComponent.prepareMoveInput(in.Tick) {
		return false, "正在传送", EntitySnapshot{}
	}
	in.Seq = c.InputSeq
	return c.owner.MoveComponent.processMoveInput(in)
}
