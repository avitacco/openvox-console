import { setTokens, escapeHtml, t } from './app.js';

const usernameEl = document.getElementById('username');
const passwordEl = document.getElementById('password');
const errorEl = document.getElementById('form-error');
const button = document.getElementById('login-button');

async function login() {
  errorEl.innerHTML = '';

  const username = usernameEl.value;
  const password = passwordEl.value;

  try {
    const res = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    });

    if (!res.ok) {
      // The same message whatever the reason. The console does not say
      // whether an account is locked - that would say the account
      // exists - so this says that lockout happens, for whoever needs
      // to know why a password they are sure of is refused.
      errorEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(
        t('Invalid username or password. After several failed attempts in a row, an account is locked for a while: wait, or ask an administrator to unlock it.'),
      )}</vox-alert>`;
      return;
    }

    const data = await res.json();
    setTokens(data.accessToken, data.refreshToken);
    window.location.href = '/';
  } catch (err) {
    errorEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
  }
}

// Why an SSO sign-in came back without signing anyone in. The server
// sends one of these reasons, never the provider's own text (see
// redirectToFailedSSO in internal/rbac/handlers.go); anything else gets
// the general message.
function ssoErrorMessage(reason) {
  switch (reason) {
    case 'denied':
      return t('Your identity provider did not let you sign in, or the sign-in was cancelled.');
    case 'refused':
      return t("Your identity provider refused the console's sign-in request. An administrator can find the reason in the console's log.");
    case 'expired':
      return t('This SSO sign-in has expired or was already used. Try again.');
    default:
      return t("SSO sign-in failed. An administrator can find the reason in the console's log.");
  }
}

const ssoError = new URLSearchParams(window.location.search).get('sso_error');
if (ssoError !== null) {
  errorEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(ssoErrorMessage(ssoError))}</vox-alert>`;
  // So a reload, or a bookmark, does not show an old failure again.
  history.replaceState(null, '', window.location.pathname);
}

button.addEventListener('click', login);
for (const el of [usernameEl, passwordEl]) {
  el.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') login();
  });
}

// The OIDC option is shown only when the console actually has a
// provider configured - unconfigured means every OIDC endpoint 503s, so
// there's nothing useful for the button to link to.
fetch('/api/v1/auth/methods')
  .then((res) => res.json())
  .then((methods) => {
    if (methods.oidc) {
      document.getElementById('oidc-login').style.display = '';
    }
  })
  .catch(() => {});
