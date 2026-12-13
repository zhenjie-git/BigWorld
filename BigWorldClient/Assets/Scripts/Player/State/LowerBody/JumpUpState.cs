using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class JumpUpState : CharacterState
    {
        public override MoveState Type => MoveState.MoveJumpUp;

        public override MoveCommand Tick(LowerBodyLayer layer, long nowMs)
            => OneShot(layer, nowMs, MoveMode.JumpUp);

        public override MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result)
            => result == MoveResult.Ceiling || (result != MoveResult.Skipped && layer.CurveNorm >= 1)
                ? MoveState.MoveJumpDown
                : null;
    }
}
