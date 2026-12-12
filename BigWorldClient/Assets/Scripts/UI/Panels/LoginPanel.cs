using TMPro;
using UnityEngine;
using UnityEngine.UI;

namespace BigWorldClient.UI.Panels
{
    public class LoginPanel : Framework.BasePanel
    {
        [SerializeField] private TMP_InputField _usernameInput;
        [SerializeField] private TMP_InputField _passwordInput;
        [SerializeField] private Button _visibilityButton;
        [SerializeField] private GameObject _hiddenIndicator;
        [SerializeField] private Button _loginButton;
        [SerializeField] private GameObject _readyLabel;
        [SerializeField] private GameObject _busyLabel;
        [SerializeField] private Text _statusText;
        [SerializeField] private Color _errorColor;
        [SerializeField] private Color _successColor;
        [SerializeField] private int _minUsernameLength;
        [SerializeField] private int _minPasswordLength;

        private LoginViewModel _vm;

        protected override void OnInit()
        {
            _vm = new LoginViewModel
            {
                MinUsernameLength = _minUsernameLength,
                MinPasswordLength = _minPasswordLength
            };

            _vm.PropertyChanged += Refresh;
            _usernameInput.onValueChanged.AddListener(value => _vm.Username = value);
            _passwordInput.onValueChanged.AddListener(value => _vm.Password = value);
            _usernameInput.onSubmit.AddListener(_ => _passwordInput.ActivateInputField());
            _passwordInput.onSubmit.AddListener(_ => _vm.Login());
            _loginButton.onClick.AddListener(_vm.Login);
            _visibilityButton.onClick.AddListener(TogglePassword);
        }

        protected override void OnShow(object args)
        {
            _usernameInput.SetTextWithoutNotify(string.Empty);
            _passwordInput.SetTextWithoutNotify(string.Empty);
            SetPasswordVisible(false);
            _vm.ClearInputs();
            if (args is string message && message.Length > 0)
                _vm.ShowFailure(message);
            _vm.SubscribeToEvents();
            RefreshControls();
            RefreshStatus();
        }

        protected override void OnHide()
        {
            _vm.UnsubscribeFromEvents();
            _passwordInput.SetTextWithoutNotify(string.Empty);
            SetPasswordVisible(false);
            _vm.ClearInputs();
        }

        private void TogglePassword()
        {
            SetPasswordVisible(_passwordInput.inputType == TMP_InputField.InputType.Password);
        }

        private void SetPasswordVisible(bool visible)
        {
            _passwordInput.inputType = visible ? TMP_InputField.InputType.Standard : TMP_InputField.InputType.Password;
            _passwordInput.ForceLabelUpdate();
            _hiddenIndicator.SetActive(!visible);
        }

        private void Refresh(string propertyName)
        {
            if (propertyName == nameof(LoginViewModel.HasError) || propertyName == nameof(LoginViewModel.StatusText))
                RefreshStatus();
            else
                RefreshControls();
        }

        private void RefreshStatus()
        {
            _statusText.text = _vm.StatusText;
            _statusText.color = _vm.HasError ? _errorColor : _successColor;
        }

        private void RefreshControls()
        {
            bool ready = !_vm.IsSubmitting;
            if (!ready) SetPasswordVisible(false);
            _usernameInput.interactable = ready;
            _passwordInput.interactable = ready;
            _visibilityButton.interactable = ready;
            _loginButton.interactable = _vm.CanSubmit;
            _readyLabel.SetActive(ready);
            _busyLabel.SetActive(!ready);
        }
    }
}
