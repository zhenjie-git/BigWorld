using BigWorldClient.Network.Protocol;
using UnityEngine;

namespace BigWorldClient
{
    public sealed class AnimationComponent
    {
        private Animator _animator;
        private Transform _transform;
        private Rigidbody _body;
        private MoveState _playing;
        private long _startMs;

        public void Init(Animator animator, Transform transform, Rigidbody body = null)
        {
            _animator = animator;
            _transform = transform;
            _body = body;
            _startMs = long.MinValue;
        }

        public void Render(MoveComponent move, StateComponent state, Vector3 position)
        {
            ApplyPose(position, move.MoveDirX, move.MoveDirZ);
            Play(state);
        }

        private void ApplyPose(Vector3 position, double dirX, double dirZ)
        {
            _transform.position = position;
            if (_body != null) _body.position = position;
            if (dirX * dirX + dirZ * dirZ <= 1e-12) return;

            float yaw = Mathf.Atan2((float)dirX, (float)dirZ) * Mathf.Rad2Deg;
            Quaternion target = Quaternion.Euler(0f, yaw, 0f);
            _transform.rotation = Quaternion.Slerp(_transform.rotation, target, 0.35f);
        }

        private void Play(StateComponent state)
        {
            var (current, startMs, progress) = state.GetAnimation();
            if (_animator == null || (_playing == current && _startMs == startMs))
                return;

            int hash = StateConfigTable.Instance.GetAnimationHash(current);
            if (hash == 0)
            {
                Debug.LogError($"[AnimationComponent] {current} 缺少动画配置");
                return;
            }

            _playing = current;
            _startMs = startMs;
            _animator.Play(hash, 0, (float)progress);
        }
    }
}
