'use strict';

const moduleDir = '/data/adb/modules/dropbear-ksu';
const ctl = moduleDir + '/bin/sshctl';
const byId = id => document.getElementById(id);
const form = byId('settings');
const fields = Array.from(form.elements).filter(element => element.name);
const authLabels = {key: '仅公钥', password: '仅密码', any: '公钥或密码', both: '公钥和密码'};
const matches = (a, b) => a && b && fields.every(f => a[f.name] === b[f.name]);
const quote = value => "'" + value.replace(/'/g, "'\\''") + "'";
let sequence = 0;
let busy = false;
let state;

function execute(command) {
  return new Promise((resolve, reject) => {
    if (!window.ksu || typeof window.ksu.exec !== 'function') {
      reject(new Error('未检测到 WebUI 接口。请使用模块操作按钮或 root 终端中的 sshctl。'));
      return;
    }
    const cb = '__sshctl_' + (++sequence);
    const timer = setTimeout(() => {
      delete window[cb];
      reject(new Error('操作超时，请刷新状态。'));
    }, 20000);
    window[cb] = (code, stdout, stderr) => {
      clearTimeout(timer);
      delete window[cb];
      if (Number(code)) reject(new Error(stderr || stdout || '执行失败'));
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
    button.disabled = busy || (!state && button.id !== 'refresh');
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
  remove.textContent = '撤销';
  remove.className = 'danger';
  remove.onclick = () => {
    if (confirm('确认撤销公钥？\n' + key.Fingerprint)) {
      run(ctl + ' key-remove ' + quote(key.Fingerprint), '已撤销公钥。');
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
  byId('state').textContent = PID ? '运行中' : '已停止';
  byId('state').classList.toggle('live', !!PID);
  byId('sessions').textContent = Sessions + ' 个连接';
  const displayed = PID ? Active : Config;
  byId('endpoint').textContent = displayed ? displayed.LISTEN_ADDRESS + ' · ' + displayed.PORT : '配置不可用';
  const pending = Config && Active && !matches(Active, Config);
  const auth = Active && authLabels[Active.AUTH_MODE];
  byId('runtime').textContent = PID
    ? 'PID ' + PID + ' · 当前认证方式为' + (auth || '未知') + (pending ? ' · 有配置待重启生效' : '')
    : '下次启动使用已保存配置';
  message('problems', (Problems || []).join('\n'));
  if (reload && Config) for (const field of fields) {
    if (field.type === 'checkbox') field.checked = Config[field.name] === '1';
    else field.value = Config[field.name];
  }
  byId('password').textContent = PasswordSet ? '已配置独立 SSH 密码。' : '尚未设置 SSH 密码。';
  byId('keys').textContent = Keys && Keys.length ? '' : '暂无授权公钥';
  (Keys || []).forEach(renderKey);
  byId('fingerprint').textContent = HostFingerprint;
  byId('log').textContent = Log || '暂无日志';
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
      failure = new Error('请检查当前认证方式和服务日志。');
    }
  } catch (error) {
    if (!failure) failure = error;
    if (!state) byId('state').textContent = '无法连接';
  } finally {
    byId('notice').classList.toggle('error', !!failure);
    const prefix = saved ? '配置已保存，但未能确认服务重启成功。' : '';
    message('notice', failure ? prefix + failure.message : success);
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
  if (restart && state.Sessions && !confirm('保存并重启会断开所有 SSH 连接，继续？')) return;
  const settings = {};
  const args = fields.map(field => {
    const value = field.type === 'checkbox' ? String(Number(field.checked)) : field.value.trim();
    settings[field.name] = value;
    return quote(field.name + '=' + value);
  });
  run(ctl + ' set ' + args.join(' '),
    restart ? '服务已重启，新配置已生效。' : '配置已保存，下次启动服务时生效。',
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
    if (state.Sessions && !confirm('这会断开所有 SSH 连接，继续？')) return;
    run('sh ' + moduleDir + '/webui.sh ' + button.dataset.op, '操作完成，请核对服务状态。');
  };
}
byId('add').onclick = async () => {
  const key = byId('publicKey').value.trim();
  if (!/^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521)|sk-(ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com) [^\r\n]+$/.test(key) || key.length >= 3000) {
    alert('请粘贴一行 OpenSSH 公钥。');
    return;
  }
  if (await run("printf '%s\\n' " + quote(key) + ' | ' + ctl + ' key-add', '已添加公钥。')) {
    byId('publicKey').value = '';
  }
};
byId('rotate').onclick = () => {
  if (confirm('替换当前主机密钥？重启后客户端将提示指纹变更。')) {
    run(ctl + ' host-rotate', '已更换主机密钥，重启后生效。');
  }
};
byId('clear').onclick = () => {
  if (confirm('清空服务日志和上一次轮转的日志？')) run(ctl + ' log-clear', '日志已清空。');
};
run('', '', {reload: true});
