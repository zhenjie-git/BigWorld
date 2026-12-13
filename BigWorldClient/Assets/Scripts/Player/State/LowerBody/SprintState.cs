using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class SprintState : CharacterState
    {
        public override MoveState Type => MoveState.MoveSprint;

        private static bool TimedOut(LowerBodyLayer layer, long nowMs)
        {
            double timeout = PlayerConfigTable.Instance.SprintToRunTime;
            return timeout > 0 && layer.ElapsedSeconds(nowMs) >= timeout;
        }

        public override MoveCommand Tick(LowerBodyLayer layer, long nowMs)
            => TimedOut(layer, nowMs) ? default : Cyclic(layer, nowMs);

        public override MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result)
        {
            if (TimedOut(layer, nowMs)) return MoveState.MoveRun;
            return result == MoveResult.Ledged ? MoveState.MoveFall : null;
        }
    }
}
