using BigWorldClient.Network.Protocol;
using Google.FlatBuffers;
using UnityEngine;

namespace BigWorldClient
{

    public sealed class PlayerConfigTable
    {
        private static PlayerConfigTable _cached;

        public float SprintToRunTime { get; private set; }
        public float FallSpeedLimit { get; private set; }
        public float Gravity { get; private set; }
        public float ColliderHeight { get; private set; }
        public float ColliderCenterY { get; private set; }
        public float ColliderRadius { get; private set; }
        public float StepHeightPercentage { get; private set; }
        public float VoxelMaxStepHeight { get; private set; }

        public static PlayerConfigTable Instance => _cached ??= Load();

        static PlayerConfigTable Load()
        {
            var table = new PlayerConfigTable();
            TextAsset asset = Resources.Load<TextAsset>("Config/PlayerConfig");
            if (asset == null)
            {
                Debug.LogError("[PlayerConfigTable] 缺少 Resources/Config/PlayerConfig.bytes（重新执行配置导出中心导出玩家配置）");
                return table;
            }

            PlayerConfigMsg msg = PlayerConfigMsg.GetRootAsPlayerConfigMsg(new ByteBuffer(asset.bytes));
            table.SprintToRunTime = msg.SprintToRunTime;
            table.FallSpeedLimit = msg.FallSpeedLimit;
            table.Gravity = msg.Gravity;
            table.ColliderHeight = msg.ColliderHeight;
            table.ColliderCenterY = msg.ColliderCenterY;
            table.ColliderRadius = msg.ColliderRadius;
            table.StepHeightPercentage = msg.StepHeightPercentage;
            table.VoxelMaxStepHeight = msg.VoxelMaxStepHeight;
            return table;
        }
    }
}
