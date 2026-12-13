package main

type EntitySnapshot struct {
	StateSnapshot
	Tick     int64
	X, Y, Z  float64
	VoxelK   int
	Airborne bool
	MoveDirX float64
	MoveDirZ float64
	FallVelY float64
}

func (e *MoveComponent) InitEntityTimeline() {
	tick := e.world.NowTick()
	e.SimTick = tick - 1
	e.LastMoveTimeMs = e.world.TickToMs(tick)
	e.owner.StateComponent.InitTimeline(e.LastMoveTimeMs)
	e.Snapshots = []EntitySnapshot{e.CaptureEntitySnapshot()}
}

func (e *MoveComponent) CaptureEntitySnapshot() EntitySnapshot {
	return EntitySnapshot{
		StateSnapshot: e.owner.StateComponent.CaptureSnapshot(),
		Tick:          e.SimTick,
		X:             e.X,
		Y:             e.Y,
		Z:             e.Z,
		VoxelK:        e.VoxelK,
		Airborne:      e.Airborne,
		MoveDirX:      e.MoveDirX,
		MoveDirZ:      e.MoveDirZ,
		FallVelY:      e.FallVelY,
	}
}

func (e *MoveComponent) RestoreEntitySnapshot(s EntitySnapshot) {
	e.SimTick = s.Tick
	e.X = s.X
	e.Y = s.Y
	e.Z = s.Z
	e.VoxelK = s.VoxelK
	e.Airborne = s.Airborne
	e.owner.StateComponent.RestoreSnapshot(s.StateSnapshot)
	e.MoveDirX = s.MoveDirX
	e.MoveDirZ = s.MoveDirZ
	e.FallVelY = s.FallVelY
}

func (e *MoveComponent) RecordEntitySnapshot() {
	e.Snapshots = append(e.Snapshots, e.CaptureEntitySnapshot())
	cutoff := e.SimTick - e.world.rollbackTicks

	start := 0
	for start < len(e.Snapshots) && e.Snapshots[start].Tick < cutoff-1 {
		start++
	}
	if start > 0 {
		e.Snapshots = append(e.Snapshots[:0], e.Snapshots[start:]...)
	}

	kept := e.Inputs[:0]
	for _, in := range e.Inputs {
		if in.Tick >= cutoff {
			kept = append(kept, in)
		}
	}
	e.Inputs = kept
}

func (e *MoveComponent) AdvanceEntityTo(toTick int64) {
	if toTick <= e.SimTick {
		return
	}
	for e.SimTick < toTick {
		next := e.SimTick + 1
		e.owner.Tick(next)
		e.SimTick = next
		e.RecordEntitySnapshot()
	}
}

func (e *MoveComponent) InsertMoveInput(in MoveInput) {
	inputs := e.Inputs
	idx := len(inputs)
	for i, cur := range inputs {
		if in.Tick < cur.Tick || (in.Tick == cur.Tick && in.Seq < cur.Seq) {
			idx = i
			break
		}
	}
	inputs = append(inputs, MoveInput{})
	copy(inputs[idx+1:], inputs[idx:])
	inputs[idx] = in
	e.Inputs = inputs
}

func (e *MoveComponent) processMoveInput(in MoveInput) (bool, string, EntitySnapshot) {
	nowTick := e.world.NowTick()

	if in.Tick > e.SimTick {
		e.AdvanceEntityTo(in.Tick - 1)
		ok, msg := e.owner.StateComponent.ApplyMoveInputToEntity(in)
		if !ok {
			return false, msg, EntitySnapshot{}
		}
		e.InsertMoveInput(in)
		e.owner.InputSeq++
		e.AdvanceEntityTo(in.Tick)
		snap := e.CaptureEntitySnapshot()
		e.AdvanceEntityTo(nowTick)
		e.LastMoveTimeMs = e.world.TickToMs(in.Tick)
		return true, "", snap
	}

	return e.RebuildEntityWithInput(in, nowTick)
}

func (e *MoveComponent) RebuildEntityWithInput(in MoveInput, nowTick int64) (bool, string, EntitySnapshot) {
	keep := len(e.Snapshots)
	for keep > 0 && e.Snapshots[keep-1].Tick >= in.Tick {
		keep--
	}
	if keep == 0 {
		return false, "回滚快照不存在", EntitySnapshot{}
	}

	undoEntity := e.CaptureEntitySnapshot()
	undoSnapshots := append([]EntitySnapshot(nil), e.Snapshots...)
	undoInputs := append([]MoveInput(nil), e.Inputs...)
	undoSeq := e.owner.InputSeq

	undo := func() {
		e.RestoreEntitySnapshot(undoEntity)
		e.Snapshots = undoSnapshots
		e.Inputs = undoInputs
		e.owner.InputSeq = undoSeq
	}

	e.InsertMoveInput(in)
	events := append([]MoveInput(nil), e.Inputs...)

	e.Snapshots = e.Snapshots[:keep]
	restore := e.Snapshots[keep-1]
	e.RestoreEntitySnapshot(restore)

	var snap EntitySnapshot
	skipped := make(map[uint64]bool)
	for i, ev := range events {
		if ev.Tick <= restore.Tick {
			continue
		}
		e.AdvanceEntityTo(ev.Tick - 1)
		if ok, msg := e.owner.StateComponent.ApplyMoveInputToEntity(ev); !ok {
			if ev.Seq == in.Seq {
				undo()
				return false, msg, EntitySnapshot{}
			}

			skipped[ev.Seq] = true
		}
		if i+1 < len(events) && events[i+1].Tick == ev.Tick {
			continue
		}
		e.AdvanceEntityTo(ev.Tick)
		if ev.Tick == in.Tick {
			snap = e.CaptureEntitySnapshot()
		}
	}

	e.AdvanceEntityTo(nowTick)

	kept := make([]MoveInput, 0, len(events))
	for _, ev := range events {
		if !skipped[ev.Seq] {
			kept = append(kept, ev)
		}
	}
	e.Inputs = kept
	cutoff := e.SimTick - e.world.rollbackTicks
	pruned := e.Inputs[:0]
	for _, ev := range e.Inputs {
		if ev.Tick >= cutoff {
			pruned = append(pruned, ev)
		}
	}
	e.Inputs = pruned
	e.owner.InputSeq = undoSeq + 1
	e.LastMoveTimeMs = e.world.TickToMs(in.Tick)
	if in.Tick < cutoff {
		snap = e.CaptureEntitySnapshot()
	}
	return true, "", snap
}
