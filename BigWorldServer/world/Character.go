package main

import (
	"time"

	"bigworld/common"
)

type Character struct {
	PlayerID         uint64
	Account          string
	GatewayID        string
	SessionID        string
	GatewayConn      *common.ConnWrapper
	Scene            *Scene
	TransferID       string
	TransferCooldown time.Time

	InputComponent
	StateComponent StateComponent
	MoveComponent
}

func (ss *WorldServer) NewCharacter(sc *Scene, phase EntityPhase) *Character {
	e := &Character{Scene: sc}
	e.InputComponent = InputComponent{owner: e}
	e.StateComponent = newStateComponent(e, ss, phase)
	e.MoveComponent = MoveComponent{owner: e, world: ss}
	return e
}

func (e *Character) Tick(tick int64) {
	cmd := e.StateComponent.Tick(tick)
	result := e.MoveComponent.Tick(cmd)
	e.StateComponent.PostTick(tick, result)
}
