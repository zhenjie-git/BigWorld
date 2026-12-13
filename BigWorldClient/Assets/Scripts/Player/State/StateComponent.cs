using BigWorldClient.Network;
using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal struct StateSnapshot
    {
        public MoveState MoveState;
        public long StateStartMs;
        public double CurveNorm;
        public UpperBodyState UpperState;
        public long UpperStartMs;
        public bool ResumeSprintAfterAirborne;

        public bool Matches(in MoveRspInfo info)
            => MoveState == info.State && StateStartMs == info.StateStartMs && CurveNorm == info.CurveNorm;

        public void ApplyCorrection(in MoveRspInfo info)
        {
            MoveState = info.State;
            StateStartMs = info.StateStartMs;
            CurveNorm = info.CurveNorm;
        }
    }

    public sealed class StateComponent
    {
        private readonly Character _owner;
        private readonly GlobalLayer _global = new();
        private readonly UpperBodyLayer _upper = new();
        private readonly LowerBodyLayer _lower = new();

        internal StateComponent(Character owner) => _owner = owner;

        public bool IsInState(MoveState state) => _lower.CurrentState == state;
        public bool IsInState(UpperBodyState state) => _upper.CurrentState == state;

        public bool CanStart(MoveEvent ev)
            => TryResolve(ev, out var lower, out var upper) && (!IsInState(lower) || !IsInState(upper));

        public bool ApplyEvent(MoveEvent ev)
        {
            if (!TryResolve(ev, out var lower, out var upper)) return false;

            var move = _owner.MoveComponent;
            _lower.ChangeState(move, lower, move.CurrentTick);
            _upper.SetState(upper, ServerClock.TickToMs(move.CurrentTick));
            return true;
        }

        private bool TryResolve(MoveEvent ev, out MoveState lower, out UpperBodyState upper)
        {
            lower = _lower.CurrentState;
            upper = _upper.CurrentState;
            return MoveTransitionTable.Instance.TryResolve(ev, _global.CurrentState, ref lower, ref upper);
        }

        internal bool TryGetMoveTarget(MoveEvent ev, out MoveState target)
            => MoveTransitionTable.Instance.TryGetTarget(ev, out target);

        internal MoveEvent? ChooseMove(bool startedMoving)
        {
            if (_lower.SprintOnMove) return MoveEvent.Sprint;
            if ((startedMoving || IsInState(MoveState.MoveIdle)) && CanStart(MoveEvent.Walk))
                return MoveEvent.Walk;
            return null;
        }

        internal MoveEvent? ChooseStop()
        {
            if (IsInState(MoveState.MoveIdle)) return null;
            if (CanStart(MoveEvent.StopHard)) return MoveEvent.StopHard;
            if (CanStart(MoveEvent.StopMed)) return MoveEvent.StopMed;
            if (CanStart(MoveEvent.StopLight)) return MoveEvent.StopLight;
            return null;
        }

        internal (MoveState State, long StartMs, double Progress) GetAnimation()
            => (_lower.CurrentState, _lower.StateStartMs, _lower.CurveNorm);

        internal void InitTimeline(long firstTick) => _lower.StateStartMs = ServerClock.TickToMs(firstTick);

        internal MoveCommand Tick(long tick) => _lower.Tick(tick);

        internal void PostTick(long tick, MoveResult result)
            => _lower.PostTick(_owner.MoveComponent, tick, result);

        internal StateSnapshot CaptureSnapshot()
        {
            return new StateSnapshot
            {
                MoveState = _lower.CurrentState,
                StateStartMs = _lower.StateStartMs,
                CurveNorm = _lower.CurveNorm,
                UpperState = _upper.CurrentState,
                UpperStartMs = _upper.StateStartMs,
                ResumeSprintAfterAirborne = _lower.ResumeSprintAfterAirborne,
            };
        }

        internal void RestoreSnapshot(in StateSnapshot snapshot)
        {
            _lower.Restore(snapshot.MoveState, snapshot.StateStartMs, snapshot.CurveNorm);
            _upper.Restore(snapshot.UpperState, snapshot.UpperStartMs);
            _lower.ResumeSprintAfterAirborne = snapshot.ResumeSprintAfterAirborne;
        }
    }
}
