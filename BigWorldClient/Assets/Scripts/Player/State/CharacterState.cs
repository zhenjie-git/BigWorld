using BigWorldClient.Network.Protocol;

namespace BigWorldClient
{
    internal abstract class CharacterState
    {
        public abstract MoveState Type { get; }

        public virtual void Enter(MoveComponent move) { }

        public virtual MoveCommand Tick(LowerBodyLayer layer, long nowMs) => default;

        public virtual MoveState? NextState(LowerBodyLayer layer, long nowMs, MoveResult result) => null;

        protected MoveCommand Cyclic(LowerBodyLayer layer, long nowMs)
        {
            if (!TryGetMotion(out var entry)) return default;
            double from = layer.CurveNorm;
            double norm = layer.ElapsedSeconds(nowMs) / entry.DurationSeconds % 1.0;
            layer.CurveNorm = norm;
            return new MoveCommand(MoveMode.Ground, entry, from, norm < from ? norm + 1 : norm);
        }

        protected MoveCommand OneShot(LowerBodyLayer layer, long nowMs, MoveMode mode = MoveMode.Ground)
        {
            if (!TryGetMotion(out var entry)) return default;
            double from = layer.CurveNorm;
            double norm = System.Math.Min(1, layer.ElapsedSeconds(nowMs) / entry.DurationSeconds);
            if (mode == MoveMode.JumpDown && norm < from) return default;
            layer.CurveNorm = norm;
            return new MoveCommand(mode, entry, from, norm);
        }

        protected bool TryGetMotion(out SimMoveState entry)
        {
            if (StateConfigTable.Instance.TryGetState(Type, out entry) && entry.DurationSeconds > 0 && entry.Curves.Count > 0)
            {
                bool jump = Type is MoveState.MoveJumpUp or MoveState.MoveJumpDown;
                if (!jump || entry.Curves.ContainsKey("y")) return true;
            }

            UnityEngine.Debug.LogError($"[CharacterState] {Type} 缺少有效的移动曲线或时长");
            return false;
        }
    }
}
