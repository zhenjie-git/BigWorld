using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class JumpDownState : CharacterState
    {
        public override MoveState Type => MoveState.MoveJumpDown;

        public override MoveCommand Tick(LowerBodyLayer layer, long nowMs)
            => OneShot(layer, nowMs, MoveMode.JumpDown);

        public override MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result)
        {
            if (result == MoveResult.Landed)
                return MoveState.MoveIdle;
            if (result == MoveResult.Skipped)
            {
                if (!TryGetMotion(out var entry) || layer.ElapsedSeconds(nowMs) / entry.DurationSeconds >= layer.CurveNorm)
                    return null;
            }
            else if (layer.CurveNorm < 1)
                return null;
            return MoveState.MoveFall;
        }
    }
}
