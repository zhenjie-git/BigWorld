package main

import (
	"bigworld/world/Config"
	"math"
)

type MoveComponent struct {
	owner *Character
	world *WorldServer

	X, Z, Y            float64
	VoxelK             int
	Airborne           bool
	MoveDirX, MoveDirZ float64
	FallVelY           float64

	LastMoveTimeMs int64
	SimTick        int64
	Snapshots      []EntitySnapshot
	Inputs         []MoveInput
}

func (e *MoveComponent) SetMoveDir(x, z float64) {
	l := math.Hypot(x, z)
	if l < 1e-4 {
		return
	}
	e.MoveDirX = x / l
	e.MoveDirZ = z / l
}

func (e *MoveComponent) WorldDelta(localX, localZ float64) (float64, float64) {
	return e.MoveDirX*localZ + e.MoveDirZ*localX,
		e.MoveDirZ*localZ - e.MoveDirX*localX
}

func AllowedDelta(dtMs int64) float64 {
	d := config.MaxMoveDelta * float64(dtMs) / 20.0
	if d < config.MaxMoveDelta {
		d = config.MaxMoveDelta
	}
	return d
}

type MoveMode uint8

const (
	moveNone MoveMode = iota
	moveGround
	moveJumpUp
	moveJumpDown
	moveFall
)

type MoveCommand struct {
	Mode     MoveMode
	Entry    config.StateConfigState
	From, To float64
}

type MoveResult uint8

const (
	moveApplied MoveResult = iota
	moveBlocked
	moveLedged
	moveLanded
	moveCeiling
)

func (e *MoveComponent) Tick(cmd MoveCommand) MoveResult {
	sc, dtMs := e.owner.Scene, e.world.moveTickMs
	if cmd.Mode == moveNone {
		return moveApplied
	}
	if cmd.Mode == moveFall {
		if e.ApplyFall(sc, dtMs) {
			return moveLanded
		}
		return moveApplied
	}

	curves := cmd.Entry.Curves
	table := config.StateConfig()
	dx := table.AxisDelta(curves["x"], cmd.From, cmd.To)
	dz := table.AxisDelta(curves["z"], cmd.From, cmd.To)
	if dx != 0 || dz != 0 {
		if cmd.Mode == moveGround {
			return e.ApplyGroundedDelta(sc, dx, dz, dtMs)
		}
		e.ApplyJumpHorizontal(sc, dx, dz, dtMs)
	}
	if cmd.Mode == moveGround {
		return moveApplied
	}
	dy := table.EvalCurve(curves["y"], cmd.To) - table.EvalCurve(curves["y"], cmd.From)
	if cmd.Mode == moveJumpUp {
		if e.ApplyJumpUp(sc, dy) {
			return moveCeiling
		}
	} else if e.ApplyJumpDown(sc, math.Min(0, dy)) {
		return moveLanded
	}
	return moveApplied
}

func GroundDropAt(g *VoxelGrid, fromX, fromZ float64, curK int, dx, dz, maxStep float64) bool {
	if g == nil || curK < 0 {
		return false
	}
	curX, curZ, ok := g.WorldToColumn(fromX, fromZ)
	if !ok {
		return false
	}
	targetX, targetZ, ok := g.WorldToColumn(fromX+dx, fromZ+dz)
	if !ok {
		return true
	}
	if targetX == curX && targetZ == curZ {
		return false
	}
	targetIdx := g.GridIndex(targetX, targetZ)
	if g.columns[targetIdx] == 0 {
		return true
	}
	resolvedK := g.ResolveTargetLayer(curX, curZ, curK, targetX, targetZ)
	if resolvedK < 0 {
		return true
	}
	curVoxel := g.voxels[g.starts[g.GridIndex(curX, curZ)]+curK]
	targetVoxel := g.voxels[g.starts[targetIdx]+resolvedK]
	return curVoxel.maxY-targetVoxel.maxY > maxStep
}

func (e *MoveComponent) ApplyGroundedDelta(sc *Scene, localX, localZ float64, dtMs int64) MoveResult {
	dx, dz := e.WorldDelta(localX, localZ)
	maxDelta := AllowedDelta(dtMs)
	vg := sc.voxelGrid
	if vg == nil {
		e.X += dx
		e.Z += dz
		return moveApplied
	}
	k := e.VoxelK
	if e.Airborne || k < 0 {
		k = vg.ResolveLayerNearY(e.X, e.Z, e.Y)
	}
	if k < 0 {
		e.X += dx
		e.Z += dz
		return moveApplied
	}
	if GroundDropAt(vg, e.X, e.Z, k, dx, dz, config.PlayerConfig().MaxStep()) {
		e.X += dx
		e.Z += dz
		return moveLedged
	}
	walkable, newK, newY := vg.ValidateGroundMove(e.X, e.Z, k, dx, dz, e.Y, config.PlayerConfig().MaxStep(), maxDelta)
	if !walkable || newK < 0 {
		return moveBlocked
	}
	e.X += dx
	e.Z += dz
	e.Y = newY
	e.VoxelK = newK
	e.Airborne = false
	return moveApplied
}

func (e *MoveComponent) ApplyJumpHorizontal(sc *Scene, localX, localZ float64, dtMs int64) {
	dx, dz := e.WorldDelta(localX, localZ)
	maxDelta := AllowedDelta(dtMs)
	vg := sc.voxelGrid
	if vg == nil {
		e.X += dx
		e.Z += dz
		return
	}
	k := e.VoxelK
	if e.Airborne || k < 0 {
		k = vg.ResolveLayerNearY(e.X, e.Z, e.Y)
	}
	if k < 0 {
		e.X += dx
		e.Z += dz
		return
	}
	walkable, _, _ := vg.ValidateGroundMove(e.X, e.Z, k, dx, dz, e.Y, config.PlayerConfig().MaxStep(), maxDelta)
	if walkable {
		e.X += dx
		e.Z += dz
	}
}

func (e *MoveComponent) TryLandOnVoxel(sc *Scene, newY float64) bool {
	vg := sc.voxelGrid
	if vg == nil {
		return false
	}
	k := vg.ResolveLayerNearY(e.X, e.Z, newY)
	top := vg.SurfaceHeight(e.X, e.Z, k)
	if k >= 0 && newY <= top {
		e.Y = top
		e.Airborne = false
		e.VoxelK = k
		return true
	}
	return false
}

func (e *MoveComponent) ApplyJumpUp(sc *Scene, dy float64) bool {
	newY := e.Y + dy
	if sc.voxelGrid != nil {
		half := config.PlayerConfig().PlayerHeight() / 2
		headTop := newY + config.PlayerConfig().PlayerCenterY() + half
		feet := newY + config.PlayerConfig().PlayerCenterY() - half
		if hit, ceilingY := sc.voxelGrid.CeilingHit(e.X, e.Z, feet, headTop); hit {
			e.Y = ceilingY - config.PlayerConfig().PlayerCenterY() - half
			e.Airborne = true
			return true
		}
	}
	e.Y = newY
	e.Airborne = true
	return false
}

func (e *MoveComponent) ApplyJumpDown(sc *Scene, dy float64) bool {
	newY := e.Y + dy
	if e.TryLandOnVoxel(sc, newY) {
		return true
	}
	e.Y = newY
	e.Airborne = true
	return false
}

func (e *MoveComponent) ApplyFall(sc *Scene, dtMs int64) bool {
	dt := float64(dtMs) / 1000.0
	if dt > 0.05 {
		dt = 0.05
	}
	e.FallVelY -= config.PlayerConfig().FallGravityMps2() * dt
	if e.FallVelY < -config.PlayerConfig().FallSpeedLimitMps() {
		e.FallVelY = -config.PlayerConfig().FallSpeedLimitMps()
	}
	return e.ApplyJumpDown(sc, e.FallVelY*dt)
}
