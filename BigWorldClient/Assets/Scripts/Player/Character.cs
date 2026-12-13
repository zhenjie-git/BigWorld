using BigWorldClient.Network;
using UnityEngine;

namespace BigWorldClient
{
    [RequireComponent(typeof(CapsuleCollider))]
    public sealed class Character : MonoBehaviour
    {
        public int SceneTemplate { get; set; }
        public string WorldId { get; set; }

        public StateComponent StateComponent { get; private set; }
        public MoveComponent MoveComponent { get; private set; }
        public InputComponent InputComponent { get; private set; }
        public AnimationComponent AnimationComponent { get; } = new();

        private void Awake()
        {
            var body = GetComponent<Rigidbody>();
            StateComponent = new StateComponent(this);
            MoveComponent = new MoveComponent(StateComponent, body);
            MoveComponent.ConfigureCollider(GetComponent<CapsuleCollider>());
            AnimationComponent.Init(GetComponentInChildren<Animator>(), transform, body);
        }

        private void OnValidate() => MoveComponent.ConfigureCollider(GetComponent<CapsuleCollider>());

        public void InitLocal(SceneVoxelGrid voxels, double spawnX, double spawnZ)
        {
            if (!MoveComponent.InitPrediction(voxels, spawnX, spawnZ)) return;

            var input = gameObject.AddComponent<PlayerInput>();
            InputComponent = new InputComponent(input, StateComponent, MoveComponent);
            AnimationComponent.Render(MoveComponent, StateComponent, MoveComponent.CurrentPosition);
        }

        internal void OnUpdate()
        {
            ProcessMoveResponses();

            long target = MoveComponent.TargetTick();
            while (MoveComponent.CurrentTick < target)
            {
                long tick = MoveComponent.BeginStep();
                InputComponent.Tick(tick);
                Tick(tick);
            }

            AnimationComponent.Render(MoveComponent, StateComponent, MoveComponent.RenderPosition());
        }

        private void Tick(long tick)
        {
            MoveCommand command = StateComponent.Tick(tick);
            MoveResult result = MoveComponent.Tick(command);
            StateComponent.PostTick(tick, result);
        }

        private void ProcessMoveResponses()
        {
            while (GameNetworkManager.Instance.TryDequeueMove(out var response))
            {
                long lastTick = MoveComponent.CurrentTick;
                if (!MoveComponent.TryCorrect(in response)) continue;

                ReplayTo(lastTick);
                MoveComponent.ResetInterpolation();
            }
        }

        private void ReplayTo(long target)
        {
            var inputs = MoveComponent.PendingInputs;
            int index = 0;
            while (MoveComponent.CurrentTick < target)
            {
                long tick = MoveComponent.BeginStep();
                while (index < inputs.Count && inputs[index].Tick <= tick)
                {
                    var input = inputs[index++];
                    if (input.Tick == tick) MoveComponent.ApplyInput(input);
                }
                Tick(tick);
            }
        }
    }
}
