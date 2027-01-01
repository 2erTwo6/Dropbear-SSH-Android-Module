'use strict';

const moduleDir = '/data/adb/modules/dropbear-ksu';
const ctl = moduleDir + '/bin/sshctl';
const byId = id => document.getElementById(id);
const form = byId('settings');
const fields = Array.from(form.elements).filter(element => element.name);
const matches = (a, b) => a && b && fields.every(f => a[f.name] === b[f.name]);
const quote = value => "'" + value.replace(/'/g, "'\\''") + "'";
let sequence = 0;
let busy = false;
let state;
let noticeText = () => '';

const languageKey = 'dropbear-ksu.language';
const t = (en, zh) => document.documentElement.lang === 'zh-CN' ? zh : en;
const labels = Array.from(document.querySelectorAll('[data-zh]'), node => [node, node.textContent]);

function setLanguage(lang) {
  document.documentElement.lang = lang;
  for (const [node, english] of labels) node.textContent = t(english, node.dataset.zh);
  byId('language').textContent = t('中文', 'English');
  byId('language').lang = t('zh-CN', 'en');
  byId('publicKey').placeholder = t('ssh-ed25519 AAAA… device-name', 'ssh-ed25519 AAAA… 设备名称');
  byId('publicKey').setAttribute('aria-label', t('OpenSSH public key', 'OpenSSH 公钥'));
}

try {
  if (localStorage.getItem(languageKey) === 'zh-CN') setLanguage('zh-CN');
} catch {
  // Some manager WebViews disable local storage.
}
byId('language').onclick = () => {
  setLanguage(t('zh-CN', 'en'));
  try { localStorage.setItem(languageKey, document.documentElement.lang); }
  catch { /* Keep the selection for this page only. */ }
  if (!state) return run('', '', {reload: true});
  render(state, false);
  message('notice', noticeText());
  controls();
};

function localizedError(en, zh) {
  const error = new Error(t(en, zh));
  error.translate = () => t(en, zh);
  return error;
}

function execute(command) {
  return new Promise((resolve, reject) => {
    if (!window.ksu || typeof window.ksu.exec !== 'function') {
      reject(localizedError('WebUI unavailable. Use the module action button or run sshctl in a root shell.', '未检测到 WebUI 接口。请使用模块操作按钮或 root 终端中的 sshctl。'));
      return;
    }
    const cb = '__sshctl_' + (++sequence);
    const timer = setTimeout(() => {
      delete window[cb];
      reject(localizedError('Operation timed out. Refresh the status.', '操作超时，请刷新状态。'));
    }, 20000);
    window[cb] = (code, stdout, stderr) => {
      clearTimeout(timer);
      delete window[cb];
      if (Number(code)) reject(stderr || stdout ? new Error(stderr || stdout) : localizedError('Command failed', '执行失败'));
      else resolve(stdout || '');
    };
    try { window.ksu.exec(command, '{}', cb); }
    catch (error) { window[cb](1, '', error.message); }
  });
}

function message(id, text) {
  byId(id).hidden = !text;
  byId(id).textContent = text;
}

function controls() {
  for (const button of document.querySelectorAll('button')) {
    button.disabled = busy || (!state && button.id !== 'refresh' && button.id !== 'language');
  }
  if (!state) return;
  const running = state.PID || state.Sessions;
  document.querySelector('[data-op=start]').disabled = busy || !!running;
  document.querySelector('[data-op=stop]').disabled = busy || !running;
  for (const button of form.querySelectorAll('button')) {
    button.disabled = busy || !state.Config;
  }
  const gateway = form.elements.GATEWAY_PORTS;
  gateway.disabled = !form.elements.REMOTE_FORWARDING.checked;
  if (gateway.disabled) gateway.checked = false;
}

function renderKey(key) {
  const item = document.createElement('article');
  const row = document.createElement('div');
  row.className = 'row';
  const name = document.createElement('strong');
  name.textContent = key.Comment || key.Type;
  const remove = document.createElement('button');
  remove.textContent = t('Revoke', '撤销');
  remove.className = 'danger';
  remove.onclick = () => {
    if (confirm(t('Revoke this public key?\n', '确认撤销公钥？\n') + key.Fingerprint)) {
      run(ctl + ' key-remove ' + quote(key.Fingerprint), ['Public key revoked.', '已撤销公钥。']);
    }
  };
  row.append(name, remove);
  const code = document.createElement('code');
  code.textContent = key.Fingerprint;
  item.append(row, code);
  byId('keys').append(item);
}

function render(data, reload) {
  state = data;
  const {PID, Sessions, Config, Active, Keys, PasswordSet, HostFingerprint, Problems, Log} = data;
  byId('state').textContent = PID ? t('Running', '运行中') : t('Stopped', '已停止');
  byId('state').classList.toggle('live', !!PID);
  byId('sessions').textContent = Sessions + t(Sessions === 1 ? ' session' : ' sessions', ' 个连接');
  const displayed = PID ? Active : Config;
  byId('endpoint').textContent = displayed ? displayed.LISTEN_ADDRESS + ' · ' + displayed.PORT : t('Configuration unavailable', '配置不可用');
  const pending = Config && Active && !matches(Active, Config);
  const authOption = Active && Array.from(form.elements.AUTH_MODE.options)
    .find(option => option.value === Active.AUTH_MODE);
  const auth = authOption ? authOption.textContent : t('unknown', '未知');
  byId('runtime').textContent = PID
    ? 'PID ' + PID + t(' · Authentication: ', ' · 当前认证方式为') + auth + (pending ? t(' · Restart to apply changes', ' · 有配置待重启生效') : '')
    : t('Saved settings will apply on the next start.', '下次启动使用已保存配置');
  message('problems', (Problems || []).join('\n'));
  if (reload && Config) for (const field of fields) {
    if (field.type === 'checkbox') field.checked = Config[field.name] === '1';
    else field.value = Config[field.name];
  }
  byId('password').textContent = PasswordSet ? t('An SSH password is set.', '已配置独立 SSH 密码。') : t('No SSH password is set.', '尚未设置 SSH 密码。');
  byId('keys').textContent = Keys && Keys.length ? '' : t('No authorized keys', '暂无授权公钥');
  (Keys || []).forEach(renderKey);
  byId('fingerprint').textContent = HostFingerprint;
  byId('log').textContent = Log || t('No logs yet', '暂无日志');
  byId('log').scrollTop = byId('log').scrollHeight;
}

async function run(command, success, {reload = false, restartWith = null} = {}) {
  if (busy) return;
  busy = true;
  controls();
  const previousPID = state && state.PID;
  let saved = false;
  let failure;
  try {
    if (command) await execute(command);
    if (restartWith) {
      saved = true;
      await execute('sh ' + moduleDir + '/webui.sh restart');
    }
  } catch (error) { failure = error; }
  try {
    render(JSON.parse(await execute(ctl + ' status')), reload && (!failure || saved));
    if (saved && !failure && (!state.PID || state.PID === previousPID || !matches(state.Active, restartWith))) {
      failure = localizedError('Check the active authentication mode and service logs.', '请检查当前认证方式和服务日志。');
    }
  } catch (error) {
    if (!failure) failure = error;
    if (!state) byId('state').textContent = t('Unable to connect', '无法连接');
  } finally {
    byId('notice').classList.toggle('error', !!failure);
    noticeText = () => {
      if (!failure) return success ? t(...success) : '';
      const prefix = saved ? t('Settings saved, but the restart could not be verified. ', '配置已保存，但未能确认服务重启成功。') : '';
      return prefix + (failure.translate ? failure.translate() : failure.message);
    };
    message('notice', noticeText());
    if (command) window.scrollTo(0, 0);
    busy = false;
    controls();
  }
  return !failure;
}

byId('refresh').onclick = () => run('', '', {reload: true});
form.elements.REMOTE_FORWARDING.onchange = controls;
function saveSettings(restart) {
  if (busy || !state || !state.Config) return;
  if (restart && state.Sessions && !confirm(t('Saving and restarting will disconnect all SSH sessions. Continue?', '保存并重启会断开所有 SSH 连接，继续？'))) return;
  const settings = {};
  const args = fields.map(field => {
    const value = field.type === 'checkbox' ? String(Number(field.checked)) : field.value.trim();
    settings[field.name] = value;
    return quote(field.name + '=' + value);
  });
  run(ctl + ' set ' + args.join(' '),
    restart ? ['Service restarted with the new settings.', '服务已重启，新配置已生效。'] : ['Settings saved. Changes take effect on the next start.', '配置已保存，下次启动服务时生效。'],
    {reload: true, restartWith: restart ? settings : null});
}
form.onsubmit = event => {
  event.preventDefault();
  saveSettings(true);
};
byId('saveOnly').onclick = () => {
  if (form.reportValidity()) saveSettings(false);
};
for (const button of document.querySelectorAll('[data-op]')) {
  button.onclick = () => {
    if (state.Sessions && !confirm(t('This will disconnect all SSH sessions. Continue?', '这会断开所有 SSH 连接，继续？'))) return;
    run('sh ' + moduleDir + '/webui.sh ' + button.dataset.op, ['Done. Check the service status.', '操作完成，请核对服务状态。']);
  };
}
byId('add').onclick = async () => {
  const key = byId('publicKey').value.trim();
  if (!/^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521)|sk-(ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com) [^\r\n]+$/.test(key) || key.length >= 3000) {
    alert(t('Paste a single OpenSSH public key on one line.', '请粘贴一行 OpenSSH 公钥。'));
    return;
  }
  if (await run("printf '%s\\n' " + quote(key) + ' | ' + ctl + ' key-add', ['Public key added.', '已添加公钥。'])) {
    byId('publicKey').value = '';
  }
};
byId('rotate').onclick = () => {
  if (confirm(t('Replace the host key? Clients will warn about the changed fingerprint after restart.', '替换当前主机密钥？重启后客户端将提示指纹变更。'))) {
    run(ctl + ' host-rotate', ['Host key replaced. Restart to apply the change.', '已更换主机密钥，重启后生效。']);
  }
};
byId('clear').onclick = () => {
  if (confirm(t('Clear the current and previous service logs?', '清空服务日志和上一次轮转的日志？'))) run(ctl + ' log-clear', ['Logs cleared.', '日志已清空。']);
};
run('', '', {reload: true});
