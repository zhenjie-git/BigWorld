using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal sealed class PassiveState : CharacterState
    {
        public override MoveState Type { get; }

        public PassiveState(MoveState type)
        {
            Type = type;
        }
    }
}
