using System;
using System.Collections.Generic;
using BigWorldClient.Network.Protocol;
using UnityEngine;

namespace BigWorldClient
{
    public enum MoveEvent
    {
        Walk, Run, Sprint, Jump, Dash, Roll, StopLight, StopMed, StopHard, Halt, DirChange,
        Equip, EquipDone, Unequip, UnequipDone
    }

    internal sealed class MoveTransitionTable
    {
        private static MoveTransitionTable _cached;
        public static MoveTransitionTable Instance => _cached ??= Load();

        private readonly Dictionary<string, EventPolicy[]> _global = new();
        private readonly Dictionary<MoveState, EventPolicy[]> _lower = new();
        private readonly Dictionary<UpperBodyState, EventPolicy[]> _upper = new();
        private readonly Dictionary<MoveEvent, MoveState> _lowerTargets = new();
        private readonly Dictionary<MoveEvent, UpperBodyState> _upperTargets = new();

        private static MoveTransitionTable Load()
        {
            try
            {
                var table = new MoveTransitionTable();
                var asset = Resources.Load<TextAsset>("Config/StateTransitionTable");
                if (asset == null) throw new InvalidOperationException("缺少 StateTransitionTable.bytes");
                var msg = TransitionTableMsg.GetRootAsTransitionTableMsg(new Google.FlatBuffers.ByteBuffer(asset.bytes));
                for (int i = 0; i < msg.EntriesLength; i++)
                    table.Add(msg.Entries(i).Value);
                table.Validate();
                return table;
            }
            catch (Exception ex)
            {
                Debug.LogError($"[MoveTransitionTable] {ex.Message}");
                return new MoveTransitionTable();
            }
        }

        private void Add(TransitionEntry entry)
        {
            EventPolicy[] row =
            {
                entry.Walk, entry.Run, entry.Sprint, entry.Jump, entry.Dash, entry.Roll,
                entry.StopLight, entry.StopMed, entry.StopHard, entry.Halt, entry.DirChange,
                entry.Equip, entry.EquipDone, entry.Unequip, entry.UnequipDone
            };
            if (Array.Exists(row, p => p > EventPolicy.Interrupt))
                throw new InvalidOperationException($"{entry.Source} 事件策略非法");

            switch (entry.Layer)
            {
                case "Global":
                    if (entry.TargetEventsLength != 0 || Array.IndexOf(row, EventPolicy.Interrupt) >= 0)
                        throw new InvalidOperationException("普通动作不能修改全局阶段");
                    _global.Add(entry.Source, row);
                    break;
                case "LowerBody":
                    if (!TryParseStateName(entry.Source, out MoveState lower))
                        throw new InvalidOperationException($"未知下半身状态 {entry.Source}");
                    _lower.Add(lower, row);
                    for (int i = 0; i < entry.TargetEventsLength; i++)
                    {
                        MoveEvent ev = Enum.Parse<MoveEvent>(entry.TargetEvents(i));
                        _lowerTargets.Add(ev, lower);
                    }
                    break;
                case "UpperBody":
                    var upper = Enum.Parse<UpperBodyState>(entry.Source);
                    _upper.Add(upper, row);
                    for (int i = 0; i < entry.TargetEventsLength; i++)
                        _upperTargets.Add(Enum.Parse<MoveEvent>(entry.TargetEvents(i)), upper);
                    break;
                default:
                    throw new InvalidOperationException($"未知状态层 {entry.Layer}");
            }
        }

        private void Validate()
        {
            if (!_global.ContainsKey("Active") || _lower.Count != MoveStateMappings.Mappings.Length ||
                _upper.Count != Enum.GetValues(typeof(UpperBodyState)).Length)
                throw new InvalidOperationException("缺少状态行");
            foreach (MoveEvent ev in Enum.GetValues(typeof(MoveEvent)))
            {
                foreach (var row in _lower.Values)
                    if ((ev <= MoveEvent.Halt || row[(int)ev] == EventPolicy.Interrupt) && !_lowerTargets.ContainsKey(ev))
                        throw new InvalidOperationException($"缺少下半身目标 {ev}");
                foreach (var row in _upper.Values)
                    if (row[(int)ev] == EventPolicy.Interrupt && !_upperTargets.ContainsKey(ev))
                        throw new InvalidOperationException($"缺少上半身目标 {ev}");
            }
        }

        public bool TryGetTarget(MoveEvent ev, out MoveState state) => _lowerTargets.TryGetValue(ev, out state);

        public bool TryResolve(MoveEvent ev, string phase, ref MoveState lower, ref UpperBodyState upper)
        {
            if (!_global.TryGetValue(phase, out var globalRow) ||
                !_lower.TryGetValue(lower, out var lowerRow) || !_upper.TryGetValue(upper, out var upperRow))
                return false;

            int i = (int)ev;
            if (i < 0 || i >= globalRow.Length || globalRow[i] == EventPolicy.Block ||
                lowerRow[i] == EventPolicy.Block || upperRow[i] == EventPolicy.Block)
                return false;

            if (lowerRow[i] == EventPolicy.Interrupt) lower = _lowerTargets[ev];
            if (upperRow[i] == EventPolicy.Interrupt) upper = _upperTargets[ev];
            return true;
        }

        private static bool TryParseStateName(string name, out MoveState state)
        {
            var mappings = MoveStateMappings.Mappings;
            for (int i = 0; i < mappings.Length; i++)
            {
                if (mappings[i].Name == name)
                {
                    state = mappings[i].State;
                    return true;
                }
            }

            state = MoveState.MoveIdle;
            return false;
        }
    }
}
