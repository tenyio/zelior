const heading = document.querySelector('#heading');
const status = document.querySelector('#status');
const setup = document.querySelector('#setup');
const login = document.querySelector('#login');
const account = document.querySelector('#account');
const logout = document.querySelector('#logout');
const cookieName = 'Admin-Token';

function view(panel, title, message = '') {
  for (const candidate of [setup, login, account]) candidate.hidden = candidate !== panel;
  heading.textContent = title;
  status.textContent = message;
}

function token() {
  const cookie = document.cookie.split('; ').find(value => value.startsWith(`${cookieName}=`));
  return cookie?.slice(cookieName.length + 1);
}

function setToken(value, expires) {
  const secure = location.protocol === 'https:' ? '; Secure' : '';
  document.cookie = `${cookieName}=${value}; Path=/; SameSite=Lax; Expires=${new Date(expires).toUTCString()}${secure}`;
}

async function api(path, { method = 'GET', data, authenticated = false } = {}) {
  const headers = {};
  if (data) headers['Content-Type'] = 'application/json';
  if (authenticated && token()) headers.Authorization = `Bearer ${token()}`;
  const response = await fetch(`/api/v1${path}`, { method, headers, body: data ? JSON.stringify(data) : undefined });
  if (response.status === 204) return;
  const payload = await response.json();
  if (authenticated && response.status === 401) {
    setToken('', 0);
    view(login, '登录', '会话已失效，请重新登录。');
  }
  if (!response.ok) throw new Error(payload.error?.message || '请求失败');
  return payload.data;
}

function onSubmit(form, action) {
  form.addEventListener('submit', async event => {
    event.preventDefault();
    const button = form.querySelector('button');
    button.disabled = true;
    status.textContent = '';
    try {
      await action(Object.fromEntries(new FormData(form)));
      form.reset();
    } catch (error) {
      const panel = form.id === 'password' ? account : form;
      if (!panel.hidden) status.textContent = error.message;
    } finally {
      button.disabled = false;
    }
  });
}

async function openAccount() {
  const user = await api('/me', { authenticated: true });
  document.querySelector('#identity').textContent = `${user.display_name}（${user.username}）`;
  view(account, '当前账号');
}

onSubmit(setup, async data => {
  await api('/setup', { method: 'POST', data });
  view(login, '登录', '超级管理员已创建，请登录。');
});

onSubmit(login, async data => {
  const credentials = await api('/auth/login', { method: 'POST', data });
  setToken(credentials.token, credentials.expires_at);
  await openAccount();
});

onSubmit(document.querySelector('#password'), async data => {
  await api('/me/password', { method: 'POST', data, authenticated: true });
  setToken('', 0);
  view(login, '登录', '密码已更新，请重新登录。');
});

logout.addEventListener('click', async () => {
  logout.disabled = true;
  try {
    await api('/auth/logout', { method: 'POST', authenticated: true });
    setToken('', 0);
    view(login, '登录');
  } catch (error) {
    if (!account.hidden) status.textContent = error.message;
  } finally {
    logout.disabled = false;
  }
});

async function start() {
  try {
    const { initialized } = await api('/setup/status');
    if (!initialized) view(setup, '初始化系统');
    else if (token()) await openAccount();
    else view(login, '登录');
  } catch (error) {
    if (login.hidden) status.textContent = error.message;
  }
}

start();
