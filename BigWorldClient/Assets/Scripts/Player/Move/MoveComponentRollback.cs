using System;
using BigWorldClient.Network;
using UnityEngine;

namespace BigWorldClient
{
    public struct MoveSnapshot
    {
        public double X, Y, Z;
        public int VoxelK;
        public bool Airborne;
        public double MoveDirX, MoveDirZ;
        public double FallVelY;
        internal StateSnapshot State;

        public bool Matches(in MoveRspInfo info)
        {
            return State.Matches(in info) && VoxelK == info.VoxelK &&
                Airborne == info.Airborne && FallVelY == info.FallVelY &&
                X == info.X && Y == info.Y && Z == info.Z &&
                (float)MoveDirX == (float)info.DirX && (float)MoveDirZ == (float)info.DirZ;
        }
    }

    public sealed partial class MoveComponent
    {
        private const int MaxCatchUpPerFrame = 2;
        private const int MaxSnapDeficit = 60;
        private const int MaxReplayTicks = 16;

        private ServerClock _clock;
        private long _simTick;
        private MoveSnapshot _prev;
        private (long Tick, MoveSnapshot Snapshot)[] _history;

        public long CurrentTick => _simTick;
        public Vector3 CurrentPosition => new((float)X, (float)Y, (float)Z);

        internal bool InitPrediction(SceneVoxelGrid voxels, double spawnX, double spawnZ)
        {
            if (_clock != null) return false;
            var clock = GameNetworkManager.Instance?.Clock;
            if (clock == null || !clock.IsSynced)
            {
                Debug.LogError("[MoveComponent] 服务器时钟尚未同步，无法初始化移动预测");
                return false;
            }

            _clock = clock;
            _history = new (long, MoveSnapshot)[MaxReplayTicks + 1];
            _pending.Clear();
            Voxels = voxels;
            X = spawnX;
            Z = spawnZ;
            Voxels.InitSpawnState(X, Z, out VoxelK, out Y);

            long firstTick = _clock.TickNow();
            _simTick = firstTick - 1;
            _state.InitTimeline(firstTick);
            ResetInterpolation();
            return true;
        }

        internal long TargetTick()
        {
            long now = Math.Max(_simTick, _clock.TickNow());
            if (now - _simTick > MaxSnapDeficit)
                _simTick = now - 1;
            return Math.Min(now, _simTick + MaxCatchUpPerFrame);
        }

        internal long BeginStep()
        {
            _prev = CaptureSnapshot();
            _history[_simTick % _history.Length] = (_simTick, _prev);
            return ++_simTick;
        }

        internal void ResetInterpolation() => _prev = CaptureSnapshot();

        internal Vector3 RenderPosition() => GetRenderPosition(_clock.NowMs());

        public Vector3 GetRenderPosition(long nowMs)
        {
            long startMs = ServerClock.TickToMs(_simTick);
            float t = Mathf.Clamp01((float)(nowMs - startMs) / TickMs);
            return new Vector3(
                (float)(_prev.X + (X - _prev.X) * t),
                (float)(_prev.Y + (Y - _prev.Y) * t),
                (float)(_prev.Z + (Z - _prev.Z) * t));
        }

        public MoveSnapshot CaptureSnapshot()
        {
            return new MoveSnapshot
            {
                X = X,
                Y = Y,
                Z = Z,
                VoxelK = VoxelK,
                Airborne = Airborne,
                MoveDirX = MoveDirX,
                MoveDirZ = MoveDirZ,
                FallVelY = FallVelY,
                State = _state.CaptureSnapshot(),
            };
        }

        public void RestoreSnapshot(in MoveSnapshot snapshot)
        {
            X = snapshot.X;
            Y = snapshot.Y;
            Z = snapshot.Z;
            VoxelK = snapshot.VoxelK;
            Airborne = snapshot.Airborne;
            MoveDirX = snapshot.MoveDirX;
            MoveDirZ = snapshot.MoveDirZ;
            FallVelY = snapshot.FallVelY;
            _state.RestoreSnapshot(in snapshot.State);
        }

        internal bool TryCorrect(in MoveRspInfo info)
        {
            if (!info.HasState) return false;

            if (info.Success)
                DiscardThrough(info.AckTick > 0 ? info.AckTick : info.SimTick);
            else
                _pending.Clear();

            bool canReplay = info.SimTick > 0 && info.SimTick < _simTick && _simTick - info.SimTick <= MaxReplayTicks;
            bool found = TryGetPrediction(info.SimTick, canReplay, out var prediction);
            if (info.Success && found && prediction.Matches(in info)) return false;

            RestoreAuthoritative(in info, in prediction);
            _simTick = canReplay ? info.SimTick : Math.Max(_simTick, info.SimTick);
            return true;
        }

        private bool TryGetPrediction(long tick, bool canReplay, out MoveSnapshot snapshot)
        {
            if (canReplay)
            {
                var record = _history[tick % _history.Length];
                if (record.Tick == tick)
                {
                    snapshot = record.Snapshot;
                    return true;
                }
            }

            snapshot = CaptureSnapshot();
            return tick == _simTick;
        }

        private void RestoreAuthoritative(in MoveRspInfo info, in MoveSnapshot predicted)
        {
            var snapshot = predicted;
            snapshot.X = info.X;
            snapshot.Y = info.Y;
            snapshot.Z = info.Z;
            snapshot.VoxelK = info.VoxelK;
            snapshot.Airborne = info.Airborne;
            snapshot.FallVelY = info.FallVelY;
            snapshot.MoveDirX = info.DirX;
            snapshot.MoveDirZ = info.DirZ;
            snapshot.State.ApplyCorrection(in info);
            RestoreSnapshot(in snapshot);
        }
    }
}
