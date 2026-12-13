using System.Collections.Generic;
using BigWorldClient.Network;
using UnityEngine;

namespace BigWorldClient
{
    public sealed class PlayerInput : MonoBehaviour
    {
        internal struct Frame
        {
            public Vector2 Movement;
            public bool StartedMoving;
            public bool Dash;
            public bool Jump;
            public bool Run;
        }

        private PlayerInputActions _actions;
        private readonly Queue<(long Tick, MoveEvent? Button, Vector2 Movement)> _commands = new();
        private Vector2 _movement;

        private void Awake()
        {
            _actions = new PlayerInputActions();
            var actions = _actions.Player;
            actions.Movement.performed += ctx => Enqueue(null, ctx.ReadValue<Vector2>());
            actions.Movement.canceled += _ => Enqueue(null);
            actions.WalkToggle.started += _ => Enqueue(MoveEvent.Run);
            actions.Dash.started += _ => Enqueue(MoveEvent.Dash);
            actions.Jump.started += _ => Enqueue(MoveEvent.Jump);
        }

        private void OnEnable() => _actions.Enable();

        private void OnDisable()
        {
            _actions.Disable();
            _commands.Clear();
            _movement = Vector2.zero;
        }

        private void OnDestroy() => _actions?.Dispose();

        private void Enqueue(MoveEvent? button, Vector2 movement = default)
        {
            var clock = GameNetworkManager.Instance?.Clock;
            if (clock != null && clock.IsSynced)
                _commands.Enqueue((clock.TickNow(), button, movement));
            else if (button == null)
                _movement = movement;
        }

        internal Frame Read(long tick)
        {
            var frame = new Frame { Movement = _movement };
            while (_commands.TryPeek(out var command) && command.Tick <= tick)
            {
                _commands.Dequeue();
                switch (command.Button)
                {
                    case MoveEvent.Dash: frame.Dash = true; break;
                    case MoveEvent.Jump: frame.Jump = true; break;
                    case MoveEvent.Run: frame.Run = true; break;
                    case null: frame.Movement = command.Movement; break;
                }
            }

            frame.StartedMoving = _movement == Vector2.zero && frame.Movement != Vector2.zero;
            _movement = frame.Movement;
            return frame;
        }
    }
}
