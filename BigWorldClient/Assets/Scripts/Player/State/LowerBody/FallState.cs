using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class FallState : CharacterState
    {
        public override MoveState Type => MoveState.MoveFall;

        public override void Enter(MoveComponent move)
        {
            move.FallVelY = 0;
        }

        public override MoveCommand Tick(LowerBodyLayer layer, long nowMs)
            => new MoveCommand(MoveMode.Fall, null, 0, 0);

        public override MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result)
            => result == MoveResult.Landed
                ? MoveState.MoveIdle
                : null;
    }
}
