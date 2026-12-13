using UnityEngine;
using UnityEngine.InputSystem;

namespace BigWorldClient
{
    public sealed class CameraController : MonoBehaviour
    {
        public static CameraController Instance { get; private set; }

        [Header("Target")]
        [SerializeField] private Transform _target;

        [Header("Orbit")]
        [SerializeField] private float _orbitSensitivity = 2f;
        [SerializeField] private float _minPitch = -30f;
        [SerializeField] private float _maxPitch = 80f;

        [Header("Zoom")]
        [SerializeField] private float _defaultDistance = 6f;
        [SerializeField] private float _minDistance = 1f;
        [SerializeField] private float _maxDistance = 10f;
        [SerializeField] private float _zoomSensitivity = 0.1f;
        [SerializeField] private float _zoomSmoothing = 4f;

        [Header("Obstacle Avoidance")]
        [SerializeField] private LayerMask _obstacleMask;
        [SerializeField] private float _obstacleCameraRadius = 0.2f;

        public Transform MainCameraTransform { get; private set; }

        private float _yaw;
        private float _pitch;
        private float _distance;
        private float _targetDistance;
        private float _zoomVelocity;
        private Vector2? _lastMousePosition;

        private void Awake()
        {
            Instance = this;
            MainCameraTransform = Camera.main?.transform;
            _distance = _targetDistance = _defaultDistance;
            if (_target == null || MainCameraTransform == null) return;

            Vector3 offset = MainCameraTransform.position - _target.position;
            if (offset == Vector3.zero) return;
            _distance = _targetDistance = offset.magnitude;
            _yaw = Mathf.Atan2(offset.x, offset.z) * Mathf.Rad2Deg;
            _pitch = -Mathf.Asin(offset.y / _distance) * Mathf.Rad2Deg;
        }

        private void OnDestroy()
        {
            if (Instance == this) Instance = null;
        }

        public void SetTarget(Transform target) => _target = target;

        private void LateUpdate()
        {
            if (_target == null || MainCameraTransform == null) return;

            var mouse = Mouse.current;
            if (mouse != null)
            {
                UpdateOrbit(mouse);
                UpdateZoom(mouse.scroll.y.ReadValue() / 120f);
            }

            Vector3 direction = Quaternion.Euler(_pitch, _yaw, 0f) * Vector3.back;
            Vector3 center = _target.position;
            MainCameraTransform.position = center + direction * DistanceToObstacle(center, direction);
            MainCameraTransform.LookAt(center);
        }

        private void UpdateOrbit(Mouse mouse)
        {
            Vector2 position = mouse.position.ReadValue();
            if (!mouse.leftButton.isPressed || !Application.isFocused ||
                position.x < 0 || position.x > Screen.width || position.y < 0 || position.y > Screen.height)
            {
                _lastMousePosition = null;
                return;
            }

            Vector2 delta = position - (_lastMousePosition ?? position);
            _lastMousePosition = position;
            if (delta.sqrMagnitude <= 0.0001f) return;

            _yaw += delta.x * _orbitSensitivity * 0.1f;
            _pitch = Mathf.Clamp(_pitch - delta.y * _orbitSensitivity * 0.1f, _minPitch, _maxPitch);
        }

        private void OnApplicationFocus(bool hasFocus)
        {
            if (!hasFocus) _lastMousePosition = null;
        }

        private void UpdateZoom(float scroll)
        {
            if (Mathf.Abs(scroll) > 0.001f)
                _targetDistance = Mathf.Clamp(_targetDistance - scroll * _zoomSensitivity, _minDistance, _maxDistance);

            _distance = Mathf.Abs(_distance - _targetDistance) <= 0.001f
                ? _targetDistance
                : Mathf.SmoothDamp(_distance, _targetDistance, ref _zoomVelocity, 1f / _zoomSmoothing);
        }

        private float DistanceToObstacle(Vector3 center, Vector3 direction)
        {
            if (_obstacleMask == 0) return _distance;
            bool blocked = Physics.SphereCast(center, _obstacleCameraRadius, direction,
                out var hit, _distance, _obstacleMask, QueryTriggerInteraction.Ignore);
            return blocked ? Mathf.Max(0.3f, hit.distance - 0.2f) : _distance;
        }
    }
}
