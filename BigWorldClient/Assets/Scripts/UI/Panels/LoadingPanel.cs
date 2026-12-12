using UnityEngine;
using UnityEngine.UI;

namespace BigWorldClient.UI.Panels
{
    public class LoadingPanel : Framework.BasePanel
    {
        [SerializeField] private Text _destination;
        [SerializeField] private Text _percentage;
        [SerializeField] private Image _progressFill;
        [SerializeField] private RectTransform _compass;
        [SerializeField] private float _rotationSpeed;

        protected override void OnShow(object args)
        {
            _destination.text = args as string;
            _compass.localRotation = Quaternion.identity;
            SetProgress(0f);
        }

        private void Update()
        {
            _compass.Rotate(0f, 0f, -_rotationSpeed * Time.unscaledDeltaTime);
        }

        public void SetProgress(float progress)
        {
            float fraction = Mathf.Clamp01(progress);
            _progressFill.fillAmount = fraction;
            int percent = fraction >= 1f ? 100 : Mathf.FloorToInt(fraction * 100f);
            _percentage.text = $"{percent}%";
        }
    }
}
