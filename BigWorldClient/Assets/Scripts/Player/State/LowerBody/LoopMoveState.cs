using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class LoopMoveState : CharacterState
    {
        public override MoveState Type { get; }

        public LoopMoveState(MoveState type)
        {
            Type = type;
        }

        public override MoveCommand Tick(LowerBodyLayer layer, long nowMs)
            => Cyclic(layer, nowMs);

        public override MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result)
            => result == MoveResult.Ledged ? MoveState.MoveFall : null;
    }
}
