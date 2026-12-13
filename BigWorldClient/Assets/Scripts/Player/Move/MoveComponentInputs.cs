using System;
using System.Collections.Generic;
using BigWorldClient.Network;
using UnityEngine;

namespace BigWorldClient
{
    internal readonly struct PendingMoveEvent
    {
        public readonly long Tick;
        public readonly MoveEvent Event;
        public readonly double DirX, DirZ;

        public PendingMoveEvent(long tick, MoveEvent ev, double dirX, double dirZ)
        {
            Tick = tick;
            Event = ev;
            DirX = dirX;
            DirZ = dirZ;
        }
    }

    public sealed partial class MoveComponent
    {
        private readonly List<PendingMoveEvent> _pending = new();

        public int PendingCount => _pending.Count;

        internal IReadOnlyList<PendingMoveEvent> PendingInputs => _pending;

        internal bool Submit(MoveEvent action, Vector3 direction)
        {
            var input = new PendingMoveEvent(_simTick, action, direction.x, direction.z);
            if (!ApplyInput(input)) return false;

            _pending.Add(input);
            Send(input);
            return true;
        }

        internal bool ApplyInput(in PendingMoveEvent input)
        {
            if (!_state.ApplyEvent(input.Event)) return false;
            SetMoveDir(input.DirX, input.DirZ);
            return true;
        }

        private void DiscardThrough(long tick)
        {
            int count = 0;
            while (count < _pending.Count && _pending[count].Tick <= tick)
                count++;
            if (count > 0) _pending.RemoveRange(0, count);
        }

        public void ResendPending()
        {
            foreach (var input in _pending)
                Send(input);
        }

        private void Send(in PendingMoveEvent input)
        {
            switch (input.Event)
            {
                case MoveEvent.Halt:
                    GameNetworkManager.Instance.SendHalt(input.Tick);
                    return;
                case MoveEvent.StopLight:
                case MoveEvent.StopMed:
                case MoveEvent.StopHard:
                    if (_state.TryGetMoveTarget(input.Event, out var stop))
                        GameNetworkManager.Instance.SendStopStart(stop, input.Tick);
                    return;
            }

            int message = input.Event switch
            {
                MoveEvent.Walk => MessageTypes.Cli2Wd_WalkStartReq,
                MoveEvent.Run => MessageTypes.Cli2Wd_RunStartReq,
                MoveEvent.Sprint => MessageTypes.Cli2Wd_SprintStartReq,
                MoveEvent.Jump => MessageTypes.Cli2Wd_JumpStartReq,
                MoveEvent.Dash => MessageTypes.Cli2Wd_DashStartReq,
                MoveEvent.Roll => MessageTypes.Cli2Wd_RollStartReq,
                MoveEvent.DirChange => MessageTypes.Cli2Wd_MoveDirChangeReq,
                _ => throw new ArgumentOutOfRangeException(nameof(input))
            };
            GameNetworkManager.Instance.SendDirStart(message, (float)input.DirX, (float)input.DirZ, input.Tick);
        }
    }
}
