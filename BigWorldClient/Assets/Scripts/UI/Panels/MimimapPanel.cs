using UnityEngine;
using UnityEngine.UI;

namespace BigWorldClient.UI.Panels
{
    public class MimimapPanel : Framework.BasePanel
    {
        [SerializeField] private GameObject _content;
        [SerializeField] private Camera _mapCamera;
        [SerializeField] private RawImage _map;
        [SerializeField] private RectTransform _heading;
        [SerializeField] private Text _zone;
        [SerializeField] private Text _world;
        [SerializeField] private Text _coordinates;
        [SerializeField] private Text _nearby;

        private PlayerController _player;
        private Vector2 _center;
        private float _nextRefresh;

        protected override void OnShow(object args)
        {
            _player = args as PlayerController;
            _nextRefresh = 0f;
            Refresh();
        }

        protected override void OnHide()
        {
            _player = null;
            _mapCamera.targetTexture.Release();
        }

        private void LateUpdate()
        {
            Refresh();
        }

        private void Refresh()
        {
            bool visible = _player != null && _player.isActiveAndEnabled && _player.Player != null;
            if (_content.activeSelf != visible)
            {
                _content.SetActive(visible);
                _nextRefresh = 0f;
            }
            if (!visible) return;

            Transform actor = _player.transform;
            Vector3 position = actor.position;
            Vector2 point = new Vector2(position.x, position.z);
            _heading.localRotation = Quaternion.Euler(0f, 0f, -actor.eulerAngles.y);

            float diameter = 2f * _mapCamera.orthographicSize;
            Rect view = _map.uvRect;
            float margin = (1f - view.width) * diameter * 0.5f;
            if (Time.unscaledTime >= _nextRefresh || (point - _center).sqrMagnitude >= margin * margin)
            {
                _center = point;
                _mapCamera.transform.position = position + Vector3.up * (_mapCamera.farClipPlane * 0.5f);
                _mapCamera.Render();
                RefreshLabels(position);
                _nextRefresh = Time.unscaledTime + 0.5f;
            }
            view.center = Vector2.one * 0.5f + (point - _center) / diameter;
            _map.uvRect = view;
        }

        private void RefreshLabels(Vector3 position)
        {
            int template = _player.Player.SceneTemplate;
            string zone = "-";
            if (ZoneTable.TryZoneAt(template, position.x, position.z, out ZoneInfo info))
                zone = info.Name;
            else if (ZoneTable.TryGetMap(template, out ZoneMap map))
                zone = map.MapName;

            _zone.text = zone;
            _world.text = _player.Player.WorldId;
            _coordinates.text = $"X {position.x:F1}   Z {position.z:F1}";
            int count = RemotePlayerManager.Instance != null ? RemotePlayerManager.Instance.VisibleCount : 0;
            _nearby.text = count.ToString();
        }
    }
}
