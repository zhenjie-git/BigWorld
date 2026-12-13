using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class ActionState : CharacterState
    {
        public override MoveState Type { get; }

        public ActionState(MoveState type)
        {
            Type = type;
        }

        public override MoveCommand Tick(LowerBodyLayer layer, long nowMs)
            => OneShot(layer, nowMs);

        public override MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result)
        {
            if (result == MoveResult.Ledged) return MoveState.MoveFall;
            if (result != MoveResult.Skipped && layer.CurveNorm >= 1) return MoveState.MoveIdle;
            return null;
        }
    }
}
