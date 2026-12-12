using System;
using System.Collections.Generic;
using UnityEngine;

namespace BigWorldClient.UI.Framework
{
    public class UILayerController : MonoBehaviour
    {
        [SerializeField] private UILayer _layerType;
        [SerializeField] private GameObject _blocker;

        public UILayer LayerType { get { return _layerType; } }
        public bool DimBackground => _blocker != null;
        public Canvas Canvas { get; private set; }
        public int PanelCount { get { return _panelStack.Count; } }

        private readonly List<BasePanel> _panelStack = new List<BasePanel>();

        public event Action<BasePanel> OnPanelHidden;
        public event Action StackChanged;

        private void Awake()
        {
            Canvas = GetComponent<Canvas>();
            UpdateBlocker();
        }

        public void Push(BasePanel panel)
        {
            PushWithArgs(panel, null);
        }

        public void PushWithArgs(BasePanel panel, object args)
        {
            if (panel == null) return;

            _panelStack.Add(panel);
            panel.RectTransform.SetParent(transform, false);
            panel.RectTransform.SetAsLastSibling();
            UpdateBlocker();
            RaiseStackChanged();
            panel.Internal_Show(args);
        }

        public void Pop()
        {
            if (_panelStack.Count == 0) return;

            var topPanel = _panelStack[_panelStack.Count - 1];
            _panelStack.RemoveAt(_panelStack.Count - 1);
            UpdateBlocker();
            RaiseStackChanged();

            topPanel.Internal_Hide(() =>
            {
                if (OnPanelHidden != null) OnPanelHidden(topPanel);
            });
        }

        public void PopTo(BasePanel target)
        {
            if (target == null) return;
            int targetIndex = _panelStack.IndexOf(target);
            if (targetIndex < 0) return;
            while (_panelStack.Count > targetIndex + 1)
                Pop();
        }

        public void PopAll()
        {
            while (_panelStack.Count > 0)
                Pop();
        }

        public void HidePanel(BasePanel panel)
        {
            if (panel == null) return;
            int index = _panelStack.IndexOf(panel);
            if (index < 0) return;

            if (index == _panelStack.Count - 1)
            {
                Pop();
                return;
            }

            _panelStack.RemoveAt(index);
            UpdateBlocker();
            RaiseStackChanged();
            panel.Internal_Hide(() =>
            {
                if (OnPanelHidden != null) OnPanelHidden(panel);
            });
        }

        private void RaiseStackChanged()
        {
            if (StackChanged != null) StackChanged();
        }

        public BasePanel Peek()
        {
            return _panelStack.Count > 0 ? _panelStack[_panelStack.Count - 1] : null;
        }

        public T GetPanel<T>() where T : BasePanel
        {
            foreach (var panel in _panelStack)
            {
                if (panel is T) return (T)panel;
            }
            return null;
        }

        public BasePanel GetPanelById(string panelId)
        {
            foreach (var panel in _panelStack)
            {
                if (panel.PanelId == panelId) return panel;
            }
            return null;
        }

        private void UpdateBlocker()
        {
            if (_blocker != null)
                _blocker.SetActive(_panelStack.Count > 0);
        }
    }
}
