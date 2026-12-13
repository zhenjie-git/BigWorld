using System;
using BigWorldClient.Network;
using UnityEngine;

namespace BigWorldClient
{
    public enum MoveMode { None, Ground, JumpUp, JumpDown, Fall }

    public enum MoveResult { Skipped, Applied, Blocked, Ledged, Landed, Ceiling }

    public readonly struct MoveCommand
    {
        public readonly MoveMode Mode;
        public readonly SimMoveState Entry;
        public readonly double From, To;

        public MoveCommand(MoveMode mode, SimMoveState entry, double from, double to)
        {
            Mode = mode;
            Entry = entry;
            From = from;
            To = to;
        }
    }

    public sealed partial class MoveComponent
    {
        public double X, Y, Z;
        public int VoxelK;
        public bool Airborne;
        public double MoveDirX, MoveDirZ;
        public double FallVelY;

        public SceneVoxelGrid Voxels { get; private set; }
        private static PlayerConfigTable Config => PlayerConfigTable.Instance;

        private readonly StateComponent _state;

        private const long TickMs = ServerClock.TickMs;
        private const double MaxMoveDelta = 0.6;
        private static readonly double StepLimit = Math.Max(MaxMoveDelta, MaxMoveDelta * TickMs / 20.0);
        private static readonly double FallStep = Math.Min(TickMs / 1000.0, 0.05);

        public MoveComponent(StateComponent state, Rigidbody body)
        {
            _state = state;
            if (body == null) return;
            if (!body.isKinematic) body.velocity = Vector3.zero;
            body.useGravity = false;
            body.isKinematic = true;
        }

        internal static void ConfigureCollider(CapsuleCollider capsule)
        {
            if (capsule == null) return;
            var config = Config;
            float height = config.ColliderHeight * (1f - config.StepHeightPercentage);
            float center = config.ColliderCenterY + (config.ColliderHeight - height) / 2f;
            capsule.radius = Mathf.Min(config.ColliderRadius, height / 2f);
            capsule.height = height;
            capsule.center = Vector3.up * center;
        }

        public void SetMoveDir(double x, double z)
        {
            double length = Math.Sqrt(x * x + z * z);
            if (length < 1e-4) return;
            MoveDirX = (float)(x / length);
            MoveDirZ = (float)(z / length);
        }

        public MoveResult Tick(in MoveCommand command)
        {
            if (command.Mode == MoveMode.None) return MoveResult.Skipped;
            if (command.Mode == MoveMode.Fall)
                return ApplyFall() ? MoveResult.Landed : MoveResult.Applied;

            double dx = AxisDelta(command, "x");
            double dz = AxisDelta(command, "z");
            MoveResult horizontal = ApplyHorizontal(dx, dz, command.Mode == MoveMode.Ground);
            if (command.Mode == MoveMode.Ground) return horizontal;

            SimCurve height = command.Entry.Curves["y"];
            double dy = height.Eval(command.To) - height.Eval(command.From);
            if (command.Mode == MoveMode.JumpUp)
                return ApplyJumpUp(dy) ? MoveResult.Ceiling : MoveResult.Applied;
            return ApplyJumpDown(Math.Min(0, dy)) ? MoveResult.Landed : MoveResult.Applied;
        }

        private static double AxisDelta(in MoveCommand command, string axis)
            => command.Entry.TryGetCurve(axis, out var curve) ? curve.AxisDelta(command.From, command.To) : 0;

        private MoveResult ApplyHorizontal(double localX, double localZ, bool grounded)
        {
            if (localX == 0 && localZ == 0) return MoveResult.Applied;

            double dx = MoveDirX * localZ + MoveDirZ * localX;
            double dz = MoveDirZ * localZ - MoveDirX * localX;
            int layer = CurrentVoxelLayer();
            if (layer < 0) return Translate(dx, dz);
            if (grounded && Voxels.GroundDropAt(X, Z, layer, dx, dz))
            {
                Translate(dx, dz);
                return MoveResult.Ledged;
            }

            if (!Voxels.ValidateGroundMove(X, Z, layer, dx, dz, StepLimit, Y, out int nextLayer, out double nextY))
                return MoveResult.Blocked;

            if (grounded)
            {
                if (nextLayer < 0) return MoveResult.Blocked;
                Y = nextY;
                VoxelK = nextLayer;
                Airborne = false;
            }
            return Translate(dx, dz);
        }

        private int CurrentVoxelLayer()
        {
            if (!Voxels.HasGrid) return -1;
            return Airborne || VoxelK < 0 ? Voxels.ResolveLayerNearY(X, Z, Y) : VoxelK;
        }

        private MoveResult Translate(double dx, double dz)
        {
            X += dx;
            Z += dz;
            return MoveResult.Applied;
        }

        private bool ApplyJumpUp(double dy)
        {
            double newY = Y + dy;
            if (Voxels.HasGrid)
            {
                double half = Config.ColliderHeight / 2.0;
                double headTop = newY + Config.ColliderCenterY + half;
                double feet = newY + Config.ColliderCenterY - half;
                if (Voxels.CeilingHit(X, Z, feet, headTop, out double ceilingY))
                {
                    Y = ceilingY - Config.ColliderCenterY - half;
                    Airborne = true;
                    return true;
                }
            }

            Y = newY;
            Airborne = true;
            return false;
        }

        private bool ApplyJumpDown(double dy)
        {
            double newY = Y + dy;
            int layer = Voxels.HasGrid ? Voxels.ResolveLayerNearY(X, Z, newY) : -1;
            if (layer >= 0)
            {
                double top = Voxels.SurfaceHeight(X, Z, layer);
                if (newY <= top)
                {
                    Y = top;
                    Airborne = false;
                    VoxelK = layer;
                    return true;
                }
            }

            Y = newY;
            Airborne = true;
            return false;
        }

        private bool ApplyFall()
        {
            FallVelY = Math.Max(FallVelY - Config.Gravity * FallStep, -Config.FallSpeedLimit);
            return ApplyJumpDown(FallVelY * FallStep);
        }
    }
}
