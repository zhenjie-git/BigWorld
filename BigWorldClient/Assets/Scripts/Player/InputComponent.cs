using UnityEngine;

namespace BigWorldClient
{
    public sealed class InputComponent
    {
        private const float DirectionInterval = 0.1f;
        private const float DirectionThreshold = 5f;

        private readonly PlayerInput _input;
        private readonly StateComponent _state;
        private readonly MoveComponent _move;
        private float _lastDirectionTime;

        public InputComponent(PlayerInput input, StateComponent state, MoveComponent move)
        {
            _input = input;
            _state = state;
            _move = move;
        }

        internal void Tick(long tick)
        {
            var input = _input.Read(tick);
            Vector3 direction = GetWorldMoveDirection(input.Movement);
            if (ChooseAction(input, direction) is MoveEvent action)
                TryStart(action, direction);
        }

        private MoveEvent? ChooseAction(PlayerInput.Frame input, Vector3 direction)
        {
            if (input.Dash && _state.CanStart(MoveEvent.Dash)) return MoveEvent.Dash;
            if (input.Jump && _state.CanStart(MoveEvent.Jump)) return MoveEvent.Jump;
            if (input.Movement == Vector2.zero) return _state.ChooseStop();

            if (input.Run && _state.CanStart(MoveEvent.Run)) return MoveEvent.Run;
            if (_state.ChooseMove(input.StartedMoving) is MoveEvent action) return action;

            if (Time.realtimeSinceStartup - _lastDirectionTime < DirectionInterval) return null;
            var current = new Vector3((float)_move.MoveDirX, 0, (float)_move.MoveDirZ);
            return Vector3.Angle(current, direction) > DirectionThreshold ? MoveEvent.DirChange : null;
        }

        private void TryStart(MoveEvent action, Vector3 direction)
        {
            if (direction == Vector3.zero && action is MoveEvent.Dash or MoveEvent.Jump)
                direction = Vector3.ProjectOnPlane(_input.transform.forward, Vector3.up).normalized;

            if (_move.Submit(action, direction) && action == MoveEvent.DirChange)
                _lastDirectionTime = Time.realtimeSinceStartup;
        }

        public Vector3 GetWorldMoveDirection(Vector2 movement)
        {
            if (movement == Vector2.zero) return Vector3.zero;

            var camera = CameraController.Instance?.MainCameraTransform;
            var direction = new Vector3(movement.x, 0, movement.y).normalized;
            return camera == null ? direction : Quaternion.Euler(0, camera.eulerAngles.y, 0) * direction;
        }
    }
}
