using System;
using System.Collections.Generic;
using System.Linq;
using BigWorldClient.Network;
using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class LowerBodyLayer
    {
        public MoveState CurrentState => _current.Type;
        public long StateStartMs { get; internal set; }
        public double CurveNorm { get; internal set; }
        public bool ResumeSprintAfterAirborne { get; internal set; }
        internal bool SprintOnMove { get; private set; }

        private static readonly Dictionary<MoveState, CharacterState> States = new CharacterState[]
        {
            new PassiveState(MoveState.MoveIdle),
            new PassiveState(MoveState.MoveLandLight),
            new LoopMoveState(MoveState.MoveWalk),
            new LoopMoveState(MoveState.MoveRun),
            new SprintState(),
            new ActionState(MoveState.MoveStopLight),
            new ActionState(MoveState.MoveStopMed),
            new ActionState(MoveState.MoveStopHard),
            new ActionState(MoveState.MoveRoll),
            new ActionState(MoveState.MoveDash),
            new JumpUpState(),
            new JumpDownState(),
            new FallState(),
        }.ToDictionary(state => state.Type);

        private CharacterState _current = States[MoveState.MoveIdle];

        public double ElapsedSeconds(long nowMs)
        {
            return Math.Max(0, nowMs - StateStartMs) / 1000.0;
        }

        public MoveCommand Tick(long tick) => _current.Tick(this, ServerClock.TickToMs(tick + 1));

        public void PostTick(MoveComponent move, long tick, MoveResult result)
        {
            SprintOnMove = false;
            long endTick = tick + 1;
            if (_current.NextState(this, ServerClock.TickToMs(endTick), result) is not MoveState next) return;

            bool sprint = CurrentState == MoveState.MoveDash || result == MoveResult.Landed && ResumeSprintAfterAirborne;
            ChangeState(move, next, endTick);
            SprintOnMove = next == MoveState.MoveIdle && sprint;
        }

        public void ChangeState(MoveComponent move, MoveState to, long tick)
        {
            if (to == CurrentState) return;

            if (to is not (MoveState.MoveJumpDown or MoveState.MoveFall))
                ResumeSprintAfterAirborne = to == MoveState.MoveJumpUp && CurrentState == MoveState.MoveSprint;

            Restore(to, ServerClock.TickToMs(tick), 0);
            _current.Enter(move);
        }

        public void Restore(MoveState state, long startMs, double normalizedTime)
        {
            SprintOnMove = false;
            _current = States[state];
            StateStartMs = startMs;
            CurveNorm = normalizedTime;
        }
    }
}
