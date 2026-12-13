namespace BigWorldClient
{
    public enum UpperBodyState { Empty, Equip, Hold, Unequip }

    internal sealed class UpperBodyLayer
    {
        public UpperBodyState CurrentState { get; private set; }
        public long StateStartMs { get; private set; }

        internal void Restore(UpperBodyState state, long startMs)
        {
            CurrentState = state;
            StateStartMs = startMs;
        }

        internal void SetState(UpperBodyState state, long nowMs)
        {
            if (CurrentState != state) Restore(state, nowMs);
        }
    }
}
