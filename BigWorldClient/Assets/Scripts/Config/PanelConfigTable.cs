using System;
using System.Collections.Generic;
using BigWorldClient.Network.Protocol;
using BigWorldClient.UI.Framework;
using Google.FlatBuffers;
using UnityEngine;

namespace BigWorldClient
{

    public sealed class PanelEntry
    {
        public string panelId;
        public string resourcePath;
        public UILayer layer;
        public bool cacheable;
        public int maxCacheCount;
        public bool closeByBack;
    }

    public sealed class PanelConfigTable
    {
        private static PanelConfigTable _cached;

        private readonly Dictionary<string, PanelEntry> _entries = new();

        public static PanelConfigTable Instance => _cached ??= Load();

        public PanelEntry GetEntry(string panelId)
        {
            return _entries.TryGetValue(panelId, out PanelEntry entry) ? entry : null;
        }

        public bool TryGetEntry(string panelId, out PanelEntry entry) => _entries.TryGetValue(panelId, out entry);

        public bool HasPanel(string panelId) => _entries.ContainsKey(panelId);

        static PanelConfigTable Load()
        {
            var table = new PanelConfigTable();
            TextAsset asset = Resources.Load<TextAsset>("Config/PanelConfig");
            if (asset == null)
            {
                Debug.LogError("[UI] Config/PanelConfig.bytes 不存在，请先在配置导出中心导出面板配置");
                return table;
            }

            PanelConfigMsg msg = PanelConfigMsg.GetRootAsPanelConfigMsg(new ByteBuffer(asset.bytes));
            for (int i = 0; i < msg.EntriesLength; i++)
            {
                var e = msg.Entries(i);
                if (!e.HasValue || string.IsNullOrWhiteSpace(e.Value.PanelId))
                {
                    Debug.LogError($"[UI] 面板配置第 {i + 1} 条缺少 panel_id");
                    return new PanelConfigTable();
                }
                string id = e.Value.PanelId;
                string layerName = e.Value.Layer;
                if (table._entries.ContainsKey(id))
                {
                    Debug.LogError($"[UI] 面板配置重复注册: {id}");
                    return new PanelConfigTable();
                }
                if (!Enum.TryParse(layerName, out UILayer layer) || Enum.GetName(typeof(UILayer), layer) != layerName)
                {
                    Debug.LogError($"[UI] 面板 {id} 的层无效: {layerName}，请重新导出面板配置");
                    return new PanelConfigTable();
                }
                long maxCacheCount = e.Value.MaxCacheCount;
                if (maxCacheCount < 1 || maxCacheCount > int.MaxValue)
                {
                    Debug.LogError($"[UI] 面板 {id} 的 max_cache_count 无效: {maxCacheCount}");
                    return new PanelConfigTable();
                }
                table._entries[id] = new PanelEntry
                {
                    panelId = id,
                    resourcePath = "UI/Panels/" + id,
                    layer = layer,
                    cacheable = e.Value.Cacheable,
                    maxCacheCount = (int)maxCacheCount,
                    closeByBack = e.Value.CloseByBack,
                };
            }

            return table;
        }
    }
}
