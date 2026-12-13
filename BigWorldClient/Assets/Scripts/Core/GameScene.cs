using System.Collections.Generic;
using System.Collections;
using System;
using BigWorldClient.Network;
using UnityEngine;

namespace BigWorldClient
{

    public class GameScene
    {

        public int Template { get; }

        public SceneID ServerScene { get; private set; }

        public string MapName { get; }

        public SceneVoxelGrid Voxels { get; }

        public Vector3 ServerSpawn { get; }

        public bool Loaded { get; private set; }

        public string PlayerPrefabPath { get; set; }

        public Action<GameScene, Character> SceneEntered { get; set; }

        readonly MonoBehaviour _runner;
        readonly Dictionary<string, VoxelGridData> _voxelByZone = new();
        SceneStreamer _streamer;
        bool _unloadStarted;
        private Character _player;

        public GameScene(SceneID serverScene, Vector3 serverSpawn, MonoBehaviour coroutineRunner, float maxStepHeight)
        {
            ServerScene = serverScene;
            Template = serverScene.Template();
            MapName = ZoneTable.MapNameOf(serverScene);
            ServerSpawn = serverSpawn;
            _runner = coroutineRunner;
            Voxels = new SceneVoxelGrid(maxStepHeight);
            _streamer = new SceneStreamer(Template, MapName, _runner);
        }

        public void LoadAsync()
        {
            if (_runner == null) return;
            _runner.StartCoroutine(LoadRoutine());
        }

        IEnumerator LoadRoutine()
        {
            EnsureVoxelGrid(ServerScene);
            if (ZoneTable.TryGetZone(ServerScene, out ZoneInfo center))
            {
                foreach (ZoneInfo zone in NeighborZones(center))
                    EnsureVoxelGrid(zone.SceneID);
            }

            yield return _streamer.LoadInitial(ServerScene, true);
            while (!_unloadStarted && !GameNetworkManager.Instance.Clock.IsSynced)
                yield return null;
            if (_unloadStarted) yield break;

            WorldPortalVisuals.EnsureForScene(MapName);
            Loaded = true;

            var prefab = Resources.Load<GameObject>(PlayerPrefabPath);
            SceneEntered?.Invoke(this, SpawnPlayer(prefab));
        }

        public Character SpawnPlayer(GameObject prefab)
        {
            if (_player != null) return _player;
            if (prefab == null || !prefab.TryGetComponent(out Character character))
            {
                Debug.LogError($"[GameScene] 无法加载角色预制体或缺少 Character 组件 {PlayerPrefabPath}");
                return null;
            }

            _player = UnityEngine.Object.Instantiate(character, ServerSpawn, Quaternion.identity);
            _player.name = "Player";
            return _player;
        }

        public void ActivatePlayer(Character character, string worldId)
        {
            character.SceneTemplate = Template;
            character.WorldId = worldId;
            character.InitLocal(Voxels, ServerSpawn.x, ServerSpawn.z);

            var cameraController = UnityEngine.Object.FindObjectOfType<CameraController>();
            if (cameraController == null) return;
            var lookPoint = character.transform.Find("CameraLookPoint");
            cameraController.SetTarget(lookPoint != null ? lookPoint : character.transform);
        }

        public void UpdateCenterZone(SceneID sceneID)
        {
            EnsureVoxelGrid(sceneID);
            _streamer.SetCenterZone(sceneID);
            ServerScene = sceneID;
        }

        public void UpdateCenterFromPosition(double x, double z)
        {
            _streamer.SetCenterFromPosition(x, z);
        }

        public void UnloadZones()
        {
            if (_unloadStarted) return;
            _unloadStarted = true;
            foreach (string sceneName in _streamer.LoadedZoneIds())
            {
                if (UnityEngine.SceneManagement.SceneManager.GetSceneByName(sceneName).IsValid())
                    _ = UnityEngine.SceneManagement.SceneManager.UnloadSceneAsync(sceneName);
            }
        }

        List<ZoneInfo> NeighborZones(ZoneInfo center)
        {
            if (!ZoneTable.TryGetMap(Template, out ZoneMap map))
                return new List<ZoneInfo>();
            return map.NeighborsWithin(center, SceneStreamer.LoadRadius);
        }

        void EnsureVoxelGrid(SceneID sceneID)
        {
            if (!ZoneTable.TryGetZone(sceneID, out ZoneInfo zone))
                return;
            if (_voxelByZone.ContainsKey(zone.Name))
                return;
            VoxelGridData grid = VoxelGridData.LoadFromResources($"VoxelData/{zone.Name}_voxels");
            if (grid == null)
            {
                Debug.LogWarning($"[GameScene] 缺少体素数据 VoxelData/{zone.Name}_voxels");
                return;
            }
            _voxelByZone[zone.Name] = grid;
            Voxels.AddGrid(grid);
        }
    }
}
