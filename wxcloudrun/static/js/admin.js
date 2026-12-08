/**
 * 课表助手 · 管理控制面板
 * 实时请求监控(SSE) + 用户/会话/成绩统计
 */

const $ = (id) => document.getElementById(id);
const TOKEN_KEY = 'admin_token';
let token = localStorage.getItem(TOKEN_KEY) || '';
// 实时请求监控: 15s 短轮询(无长连接, 不占用服务线程)
let reqPollTimer = null;
let reqSince = 0;
let reqCount = 0;
let auditPollTimer = null;
let mentorPollTimer = null;

// ============================================================
// 通用
// ============================================================
function fmtTs(ts) { return ts; }
function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g,
    c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
function statusClass(code) {
  if (code < 300) return 's2xx';
  if (code < 400) return 's3xx';
  if (code === 401 || code === 403) return 's401';
  if (code < 500) return 's4xx';
  return 's5xx';
}
/** 成绩 → 绩点（官方 4.0 量表, 与后端/桌面端一致）; 非正式成绩返回 -1 */
const LEVEL_MAP = {
  '优': 4.0, '优秀': 4.0, '优+': 4.0, '优秀+': 4.0,
  '优-': 3.7, '优秀-': 3.7,
  '良+': 3.3, '良好+': 3.3, '良': 3.0, '良好': 3.0, '良-': 2.7, '良好-': 2.7,
  '中+': 2.3, '中等+': 2.3, '中': 2.0, '中等': 2.0, '中-': 1.5, '中等-': 1.5,
  '及格': 1.0, '通过': 1.0, '不及格': 0, '不通过': 0
};
function scoreToGp(score) {
  const s = String(score == null ? '' : score).trim();
  if (s in LEVEL_MAP) return LEVEL_MAP[s];
  if (/缓考|缺考|免修|作弊|违纪|取消|旷考|休学/.test(s)) return -1;
  const v = parseFloat(s);
  if (isNaN(v)) return -1;
  if (v >= 90) return 4.0;
  if (v >= 85) return 3.7;
  if (v >= 82) return 3.3;
  if (v >= 78) return 3.0;
  if (v >= 75) return 2.7;
  if (v >= 72) return 2.3;
  if (v >= 68) return 2.0;
  if (v >= 64) return 1.5;
  if (v >= 60) return 1.0;
  return 0;
}
/** 按学期加权平均绩点 Σ(学分×绩点)/Σ学分 */
function semesterGpa(grades) {
  const groups = {};
  (grades || []).forEach(x => {
    const k = (x.academic_year || '') + '-' + (x.semester || '');
    if (!groups[k]) groups[k] = { w: 0, c: 0 };
    const credit = parseFloat(x.credit) || 0;
    if (credit <= 0) return;
    let gp = parseFloat(x.grade_point) || 0;
    if (gp === 0) gp = scoreToGp(x.score);
    if (gp < 0) return;
    groups[k].w += credit * gp;
    groups[k].c += credit;
  });
  return Object.keys(groups).sort().reverse().map(k => {
    const g = groups[k];
    return { sem: k, gpa: g.c > 0 ? (g.w / g.c).toFixed(2) : '-', credits: g.c.toFixed(1) };
  });
}

async function api(path, opts = {}) {
  const headers = Object.assign({}, opts.headers || {});
  if (token) headers['X-Admin-Token'] = token;
  if (opts.body) headers['Content-Type'] = 'application/json';
  const res = await fetch(path, Object.assign({}, opts, { headers }));
  if (res.status === 401) { logout(); throw new Error('未授权'); }
  return res.json();
}

// ============================================================
// 登录 / 退出
// ============================================================
function show(view) {
  $('loginView').classList.toggle('hidden', view !== 'login');
  $('mainView').classList.toggle('hidden', view !== 'main');
}

async function checkLogin() {
  if (!token) { show('login'); return; }
  try {
    const r = await api('/api/admin/check');
    // 轻量启动: 只拉仪表盘/会话/公告; 用户与成绩统计切到对应 Tab 才加载
    if (r.logged_in) { show('main'); startPoll(); loadSummary(); loadSessions(); loadAnnouncement(); }
    else { logout(); }
  } catch (e) { logout(); }
}

function logout() {
  token = '';
  localStorage.removeItem(TOKEN_KEY);
  stopPoll();
  show('login');
}

$('loginBtn').addEventListener('click', async () => {
  const pwd = $('adminPwd').value;
  $('loginErr').classList.add('hidden');
  try {
    const r = await fetch('/api/admin/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password: pwd })
    }).then(res => res.json());
    if (r.success) {
      token = r.token;
      localStorage.setItem(TOKEN_KEY, token);
      show('main');
      startPoll(); loadSummary(); loadSessions(); loadAnnouncement();
    } else {
      $('loginErr').textContent = r.message || '登录失败';
      $('loginErr').classList.remove('hidden');
    }
  } catch (e) {
    $('loginErr').textContent = '网络错误';
    $('loginErr').classList.remove('hidden');
  }
});
$('adminPwd').addEventListener('keydown', e => { if (e.key === 'Enter') $('loginBtn').click(); });
$('logoutBtn').addEventListener('click', () => { api('/api/admin/logout', { method: 'POST' }).catch(() => {}); logout(); });

// ============================================================
// 实时请求(15s 轮询 + 本地筛选/分页/导出)
// ============================================================
let reqBuf = [];        // 请求缓冲(全部, 上限与后端一致 800)
let reqPaused = false;
let reqPage = 1;        // 当前页码(每页 100)
const REQ_PAGE_SIZE = 100;

function reqFilters() {
  return {
    status: $('fStatus').value,
    method: $('fMethod').value,
    timeSec: Number($('fTime').value) || 0,
    sid: $('fSid').value.trim().toLowerCase(),
    path: $('fPath').value.trim().toLowerCase()
  };
}

/** 单条请求是否通过当前筛选 */
function reqMatch(r, f) {
  if (f.status === '401' && r.status !== 401) return false;
  if (f.status === '2' && !(r.status >= 200 && r.status < 300)) return false;
  if (f.status === '4' && !(r.status >= 400 && r.status < 500)) return false;
  if (f.status === '5' && !(r.status >= 500)) return false;
  if (f.method && r.method !== f.method) return false;
  if (f.timeSec && !(r.t && Date.now() / 1000 - r.t <= f.timeSec)) return false;
  if (f.sid && !String(r.sid || '').toLowerCase().includes(f.sid)) return false;
  if (f.path && !String(r.path || '').toLowerCase().includes(f.path)) return false;
  return true;
}

/** 重渲染请求列表(按筛选 + 分页); force=true 时暂停状态下也允许(翻页/导出) */
function renderReqs(force) {
  if (reqPaused && !force) return;
  const f = reqFilters();
  const list = $('reqList');
  const matched = reqBuf.filter(r => reqMatch(r, f));
  // 统计摘要
  const total = matched.length;
  const slow = matched.filter(r => r.ms >= 2000).length;
  const err5 = matched.filter(r => r.status >= 500).length;
  const auth401 = matched.filter(r => r.status === 401).length;
  $('reqStats').textContent = `匹配 ${total} 条 · 5xx ${err5} 条 · 401 ${auth401} 条 · 慢请求 ${slow} 条`;
  // 分页: "跟随最新"勾选时恒在最后一页
  const pages = Math.max(1, Math.ceil(total / REQ_PAGE_SIZE));
  const follow = $('autoScroll').checked;
  if (follow) reqPage = pages;
  reqPage = Math.min(Math.max(1, reqPage), pages);
  const start = (reqPage - 1) * REQ_PAGE_SIZE;
  const rows = matched.slice(start, start + REQ_PAGE_SIZE).map(reqRowHtml).join('');
  list.innerHTML = rows || (reqBuf.length
    ? '<div class="req-empty">无匹配请求，试试放宽筛选条件</div>'
    : '<div class="req-empty">暂无请求 — 小程序产生请求后会实时出现在这里</div>');
  $('pgInfo').textContent = `第 ${reqPage} / ${pages} 页 · 共 ${total} 条`;
  $('pgPrev').disabled = reqPage <= 1;
  $('pgNext').disabled = reqPage >= pages;
  if (follow) list.scrollTop = list.scrollHeight;
}

function reqRowHtml(r) {
  const msCls = r.ms >= 2000 ? 'ms-slow' : '';
  return `<div class="req-row" title="${esc(r.path || '')} · ${esc(r.ip || '-')}">` +
    `<span class="req-id">#${r.id}</span>` +
    `<span class="req-time">${esc(fmtTs(r.ts))}</span>` +
    `<span class="req-method m-${esc(String(r.method || '').toLowerCase())}">${esc(r.method)}</span>` +
    `<span class="req-path">${esc(r.path)}</span>` +
    `<span class="req-status ${statusClass(r.status)}">${r.status}</span>` +
    `<span class="req-ms ${msCls}">${r.ms}ms</span>` +
    `<span class="req-sid">${esc(r.sid || '-')}</span>` +
    `<span class="req-ip">${esc(r.ip || '-')}</span>` +
    `</div>`;
}

/** 导出当前筛选结果(全部匹配, 含 BOM 便于 Excel 打开中文) */
function exportReqs() {
  const f = reqFilters();
  const rows = reqBuf.filter(r => reqMatch(r, f));
  if (!rows.length) { alert('当前筛选下没有可导出的请求'); return; }
  const head = ['序号', '时间', '方法', '路径', '状态', '耗时ms', '学号(脱敏)', 'IP'];
  const lines = rows.map(r => [
    r.id, r.ts, r.method,
    '"' + String(r.path || '').replace(/"/g, '""') + '"',
    r.status, r.ms, r.sid || '', r.ip || ''
  ].join(','));
  const csv = '\ufeff' + [head.join(',')].concat(lines).join('\r\n');
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }));
  const d = new Date();
  const p = n => String(n).padStart(2, '0');
  a.download = `requests_${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}_${p(d.getHours())}${p(d.getMinutes())}.csv`;
  document.body.appendChild(a);
  a.click();
  URL.revokeObjectURL(a.href);
  a.remove();
}

function startPoll() {
  stopPoll();
  const status = $('sseStatus');
  status.textContent = '● 监控中';
  status.className = 'sse-status ok';
  fetchReqs();
  reqPollTimer = setInterval(fetchReqs, 15000);
}

function stopPoll() {
  if (reqPollTimer) { clearInterval(reqPollTimer); reqPollTimer = null; }
}

/** 拉取 reqSince 之后的请求记录(15s 轮询, 短请求立即释放服务线程) */
async function fetchReqs() {
  try {
    const r = await api('/api/admin/requests?since=' + reqSince);
    if (!r.success) return;
    (r.requests || []).forEach(x => {
      reqBuf.push(x);
      if (reqBuf.length > 800) reqBuf = reqBuf.slice(-800);
      if (x.id > reqSince) reqSince = x.id;
    });
    const status = $('sseStatus');
    status.textContent = '● 监控中';
    status.className = 'sse-status ok';
    renderReqs();
  } catch (e) {
    const status = $('sseStatus');
    status.textContent = '● 监控异常';
    status.className = 'sse-status warn';
  }
}

$('reqClear').addEventListener('click', () => { reqBuf = []; reqPage = 1; renderReqs(true); });
$('reqExport').addEventListener('click', exportReqs);
$('reqPause').addEventListener('click', () => {
  reqPaused = !reqPaused;
  $('reqPause').textContent = reqPaused ? '▶ 继续' : '⏸ 暂停';
  if (!reqPaused) renderReqs(true);
});
$('pgPrev').addEventListener('click', () => { if (reqPage > 1) { reqPage--; renderReqs(true); } });
$('pgNext').addEventListener('click', () => { reqPage++; renderReqs(true); });
// 取消"跟随最新"时跳到最后一页, 便于从最新处往回翻
$('autoScroll').addEventListener('change', () => {
  if (!$('autoScroll').checked) { reqPage = Math.max(1, Math.ceil(reqBuf.length / REQ_PAGE_SIZE)); }
  renderReqs(true);
});
['fStatus', 'fMethod', 'fTime', 'fSid', 'fPath'].forEach(id => {
  $(id).addEventListener('input', () => { if (!$('autoScroll').checked) reqPage = 1; renderReqs(); });
  $(id).addEventListener('change', () => { if (!$('autoScroll').checked) reqPage = 1; renderReqs(); });
});

// ============================================================
// 仪表盘统计
// ============================================================
async function loadSummary(force) {
  try {
    const r = await api('/api/admin/summary' + (force ? '?refresh=1' : ''));
    if (!r.success) return;
    const up = r.uptime_sec;
    const upTxt = up >= 86400 ? Math.floor(up / 86400) + '天' + Math.floor(up % 86400 / 3600) + '时'
      : up >= 3600 ? Math.floor(up / 3600) + '时' + Math.floor(up % 3600 / 60) + '分' : up + '秒';
    $('statRow').innerHTML = `
      <div class="stat-card"><div class="num">${r.online_sessions}</div><div class="lbl">在线会话</div></div>
      <div class="stat-card"><div class="num">${r.total_users}</div><div class="lbl">累计用户</div></div>
      <div class="stat-card"><div class="num">${r.requests_total}</div><div class="lbl">本次运行请求</div></div>
      <div class="stat-card"><div class="num">${upTxt}</div><div class="lbl">运行时长</div></div>
      <div class="stat-card"><div class="num">${r.counts.courses}</div><div class="lbl">课表记录</div></div>
      <div class="stat-card"><div class="num">${r.counts.exams}</div><div class="lbl">考试记录</div></div>
      <div class="stat-card"><div class="num">${r.counts.grades}</div><div class="lbl">成绩记录</div></div>
      <div class="stat-card"><div class="num">${r.counts.evaluations}</div><div class="lbl">评教记录</div></div>`;
  } catch (e) {}
}

// ============================================================
// 用户列表
// ============================================================
let allUsersCache = [];

async function loadUsers(force) {
  try {
    const r = await api('/api/admin/users' + (force ? '?refresh=1' : ''));
    if (!r.success) return;
    allUsersCache = r.users;
    renderUsers();
  } catch (e) {}
}

function renderUsers() {
  const kw = $('userSearch').value.trim().toLowerCase();
  const users = allUsersCache.filter(u =>
    !kw || String(u.student_id).toLowerCase().includes(kw) ||
    String(u.name || '').toLowerCase().includes(kw));
  const box = $('userList');
  box.innerHTML = '<div class="table-head user-row">' +
    '<span>学号</span><span>姓名</span><span>课表</span><span>考试</span><span>成绩</span><span>最高GPA</span><span>学期</span><span>30天活跃</span><span>最近活跃</span><span>状态</span><span>操作</span></div>';
  users.forEach(u => {
    const row = document.createElement('div');
    row.className = 'user-row clickable';
    row.innerHTML =
      `<span class="mono">${esc(u.student_id)}</span>` +
      `<span>${esc(u.name || u.student_id)}</span>` +
      `<span>${u.courses}</span><span>${u.exams}</span><span>${u.grades}</span>` +
      `<span>${u.best_gpa != null ? u.best_gpa : '-'}</span>` +
      `<span>${esc(u.semester || '-')}</span>` +
      `<span>${u.active_days_30 || 0} 天</span>` +
      `<span>${esc(u.last_active || '-')}</span>` +
      `<span class="badge ${u.online ? 'on' : ''}">${u.online ? '在线' : '离线'}</span>` +
      `<button class="ghost small grade-btn" data-sid="${esc(u.student_id)}">📊 成绩</button>`;
    row.addEventListener('click', () => openUser(u.student_id));
    box.appendChild(row);
  });
  // 成绩按钮单独绑定(阻止冒泡, 与整行点击行为一致但更明确)
  box.querySelectorAll('.grade-btn').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      openUser(btn.dataset.sid);
    });
  });
  if (!users.length) box.innerHTML += '<p class="dim center">无匹配用户</p>';
}

$('userSearch').addEventListener('input', renderUsers);

/** 获取缺失姓名: 后端用默认密码(学号+@Njust)尝试登录教务补齐(每批最多 5 人) */
$('fetchNamesBtn').addEventListener('click', async () => {
  const btn = $('fetchNamesBtn');
  const msg = $('fetchNamesMsg');
  btn.disabled = true;
  msg.textContent = '正在尝试登录教务获取姓名(每批最多 5 人, 约需 1 分钟)…';
  try {
    const r = await api('/api/admin/fetch-names', { method: 'POST' });
    if (r.success) {
      msg.textContent = r.message + (r.ok && r.ok.length
        ? ' | 成功: ' + r.ok.map(x => x.sid + '(' + x.name + ')').join('、') : '');
      if (r.ok && r.ok.length) loadUsers();
    } else {
      msg.textContent = '获取失败: ' + (r.message || '未知错误');
    }
  } catch (e) {
    msg.textContent = '请求失败';
  }
  btn.disabled = false;
});

async function openUser(sid) {
  try {
    const r = await api('/api/admin/users/' + encodeURIComponent(sid));
    if (!r.success) return;
    $('drawerTitle').textContent = '用户 ' + sid;
    const g = r.grades;
    const totalCredit = g.reduce((s, x) => s + (parseFloat(x.credit) || 0), 0);
    let best = null;
    g.forEach(x => { const gp = parseFloat(x.grade_point) || 0; if (gp > 0 && (!best || gp > best)) best = gp; });
    const semHtml = semesterGpa(g).map(x =>
      `<div class="drawer-sem"><b>${esc(x.sem)}</b> · 绩点 ${x.gpa} · ${x.credits}学分</div>`
    ).join('');
    const courseHtml = r.courses.map(c => `<div class="chip">${esc(c.name)}<i>${esc(c.semester)}</i></div>`).join('');
    $('drawerBody').innerHTML = `
      <div class="drawer-grid">
        <div class="card"><h3>概览</h3>
          <p>成绩 ${g.length} 门 · 总学分 ${totalCredit.toFixed(1)} · 最高绩点 ${best ? best.toFixed(2) : '-'}</p>
          <p>考试 ${r.exams.length} 场 · 评教批次 ${r.evaluations.length} 个</p>
        </div>
        <div class="card"><h3>各学期成绩</h3>${semHtml || '<p class="dim">无成绩</p>'}</div>
      </div>
      <div class="card"><h3>课表(${r.courses.length} 门)</h3>
        <div class="chips">${courseHtml || '<p class="dim">无课表</p>'}</div>
      </div>
      <div class="card"><h3>成绩明细</h3>
        <div class="table-head grade-row"><span>课程</span><span>分数</span><span>绩点</span><span>学分</span><span>学期</span></div>
        ${g.slice(0, 200).map(x => `<div class="grade-row"><span>${esc(x.course_name)}</span><span>${esc(x.score)}</span><span>${x.grade_point || '-'}</span><span>${x.credit || '-'}</span><span>${esc((x.academic_year||'') + '-' + (x.semester||''))}</span></div>`).join('') || '<p class="dim">无成绩</p>'}
      </div>`;
    $('drawer').classList.remove('hidden');
  } catch (e) {}
}
$('drawerClose').addEventListener('click', () => $('drawer').classList.add('hidden'));

// ============================================================
// 在线会话
// ============================================================
async function loadSessions() {
  try {
    const r = await api('/api/admin/sessions');
    if (!r.success) return;
    const box = $('sessionList');
    box.innerHTML = '<div class="table-head user-row session-row"><span>学号</span><span>姓名</span><span>token</span><span>活跃于</span><span>操作</span></div>';
    r.sessions.forEach(s => {
      const row = document.createElement('div');
      row.className = 'user-row session-row';
      const act = s.active_sec < 60 ? '刚刚' : s.active_sec < 3600 ? Math.floor(s.active_sec / 60) + '分钟前' : Math.floor(s.active_sec / 3600) + '小时前';
      row.innerHTML = `<span class="mono">${esc(s.student_id)}</span><span>${esc(s.name || '-')}</span><span class="mono">${esc(s.token)}</span><span>${act}</span><span><button class="ghost small session-del">删除</button></span>`;
      row.querySelector('.session-del').addEventListener('click', () => deleteSession(s.student_id));
      box.appendChild(row);
    });
    if (!r.sessions.length) box.innerHTML += '<p class="dim center">当前无在线会话</p>';
  } catch (e) {}
}

// ============================================================
// 成绩统计
// ============================================================
function barChart(el, data, color) {
  const entries = Object.entries(data);
  const max = Math.max(1, ...entries.map(([, v]) => v));
  el.innerHTML = entries.map(([k, v]) => `
    <div class="bar-col">
      <div class="bar-val">${v}</div>
      <div class="bar" style="height:${Math.round(v / max * 120)}px;background:${color}"></div>
      <div class="bar-lbl">${esc(k)}</div>
    </div>`).join('');
}

async function loadGradeStats(force) {
  try {
    const [r, tr] = await Promise.all([
      api('/api/admin/stats/grades' + (force ? '?refresh=1' : '')),
      api('/api/admin/stats/requests').catch(() => null)
    ]);
    if (!r.success) return;
    barChart($('levelChart'), r.level_dist, 'linear-gradient(180deg,#8b7cf7,#6a5ae0)');
    barChart($('gpaChart'), r.gpa_hist, 'linear-gradient(180deg,#5ad0a8,#2fa882)');
    // 请求趋势(最近 60 分钟)
    if (tr && tr.success && tr.minutes) {
      const entries = Object.entries(tr.minutes);
      const max = Math.max(1, ...entries.map(([, v]) => v));
      $('reqTrendChart').innerHTML = entries.length
        ? entries.slice(-60).map(([k, v]) => `
          <div class="bar-col">
            <div class="bar-val">${v}</div>
            <div class="bar" style="height:${Math.round(v / max * 110)}px;background:linear-gradient(180deg,#7c6be8,#5ad0a8)"></div>
            <div class="bar-lbl">${esc(k)}</div>
          </div>`).join('')
        : '<p class="dim center">暂无请求数据</p>';
    }
    // 各学期平均绩点(横向条形, 0-4.0)
    const sem = $('semAvgChart');
    sem.innerHTML = r.sem_gpa.length ? r.sem_gpa.slice(0, 12).map(s => `
      <div class="sem-row">
        <span class="sem-lbl">${esc(s.sem)}</span>
        <div class="sem-track"><div class="sem-bar" style="width:${Math.min(100, Math.round(s.gpa / 4 * 100))}%"></div></div>
        <span class="sem-val">${s.gpa} <i>(${s.credits}学分)</i></span>
      </div>`).join('') : '<p class="dim center">暂无成绩数据</p>';
  } catch (e) {}
}

// ============================================================
// Tab 切换(重数据 Tab 首次切入才加载, 避免登录时集中触发重聚合)
// ============================================================
const tabLoaded = {};
document.querySelectorAll('.tab').forEach(tab => {
  tab.addEventListener('click', () => {
    document.querySelectorAll('.tab').forEach(t => t.classList.remove('active'));
    tab.classList.add('active');
    document.querySelectorAll('.panel').forEach(p => p.classList.remove('active'));
    const t = tab.dataset.tab;
    $('panel-' + t).classList.add('active');
    if (t === 'analytics' && !tabLoaded.analytics) { tabLoaded.analytics = true; loadAnalytics(); }
    if (t === 'users' && !tabLoaded.users) { tabLoaded.users = true; loadUsers(); }
    if (t === 'grades' && !tabLoaded.grades) { tabLoaded.grades = true; loadGradeStats(); }
    if (t === 'services' && !tabLoaded.services) {
      tabLoaded.services = true;
      loadCampusServices();
      loadCampusServiceLeads();
    }
    if (t === 'materials' && !tabLoaded.materials) {
      tabLoaded.materials = true;
      loadCampusMaterials();
    }
    if (t === 'splash') loadSplashAd();
    if (t === 'feedback' && !tabLoaded.feedback) { tabLoaded.feedback = true; loadFeedback(); }
    if (t === 'system') {
      tabLoaded.system = true;
      loadFreeclassAccount();
      loadAuditStatus();
      loadMentorStatus();
    }
  });
});

// ============================================================
// 信息中心
// ============================================================
let contentBoardState = {
  updated: '',
  announcements: [],
  competitions: [],
  community: { name: '', qq: '', note: '' }
};

function boardDate() {
  try {
    return new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' })
      .format(new Date());
  } catch (e) {
    return new Date().toISOString().slice(0, 10);
  }
}

function boardID(prefix) {
  return prefix + '-' + Date.now() + '-' + Math.random().toString(16).slice(2, 8);
}

const ANNOUNCEMENT_TYPES = [
  ['notice', '一般公告'],
  ['maintenance', '维护通知'],
  ['feature', '功能更新'],
  ['deadline', '重要期限'],
  ['issue', '已知问题']
];
const ANNOUNCEMENT_PRIORITIES = [
  ['normal', '普通'],
  ['important', '重要'],
  ['urgent', '紧急']
];
function boardOptions(items, selected) {
  return items.map(([value, label]) =>
    `<option value="${value}" ${value === selected ? 'selected' : ''}>${label}</option>`
  ).join('');
}

function normalizeAnnouncementItem(item) {
  return Object.assign({
    id: boardID('ann'),
    title: '',
    body: '',
    type: 'notice',
    priority: 'normal',
    audience: '',
    action: '',
    published_at: boardDate(),
    effective_at: '',
    expires_at: '',
    pinned: false,
    enabled: true
  }, item || {});
}

function normalizeCompetitionItem(item) {
  return Object.assign({
    id: boardID('comp'),
    title: '',
    summary: '',
    body: '',
    published_at: boardDate(),
    deadline: '',
    source_url: '',
    enabled: true
  }, item || {});
}

function normalizeBoard(board) {
  const value = board || {};
  return {
    updated: value.updated || '',
    announcements: (Array.isArray(value.announcements) ? value.announcements : [])
      .map(normalizeAnnouncementItem),
    competitions: (Array.isArray(value.competitions) ? value.competitions : [])
      .map(normalizeCompetitionItem),
    community: Object.assign({ name: '', qq: '', note: '' }, value.community || {})
  };
}

function renderCompetitionEditor(item, index) {
  return `
    <article class="bc-editor-item" data-type="competition" data-index="${index}">
      <div class="bc-item-head">
        <strong>竞赛 ${index + 1}</strong>
        <button class="ghost tiny" data-action="remove">删除</button>
      </div>
      <div class="bc-fields two">
        <label>标题<input class="bc-input" data-field="title" maxlength="100"
          value="${esc(item.title || '')}" placeholder="竞赛名称"></label>
        <label>发布日期<input class="bc-input" data-field="published_at" type="date"
          value="${esc(String(item.published_at || '').slice(0, 10))}"></label>
      </div>
      <div class="bc-fields two">
        <label>截止日期（可空）<input class="bc-input" data-field="deadline" type="date"
          value="${esc(String(item.deadline || '').slice(0, 10))}"></label>
        <label>原文链接<input class="bc-input" data-field="source_url" maxlength="500"
          value="${esc(item.source_url || '')}" placeholder="https://xspace.njust.edu.cn/..."></label>
      </div>
      <label>摘要（可空，最多 300 字）<textarea class="ann-input bc-body" data-field="summary" maxlength="300"
        placeholder="用于竞赛列表的简短说明">${esc(item.summary || '')}</textarea></label>
      <label>正文（可空，最多 3000 字）<textarea class="ann-input bc-body" data-field="body" maxlength="3000"
        placeholder="更多说明；摘要和正文至少填一项">${esc(item.body || '')}</textarea></label>
      <div class="bc-flags">
        <label class="chk-label"><input type="checkbox" data-field="enabled" ${item.enabled ? 'checked' : ''}> 显示</label>
      </div>
    </article>`;
}

function renderAnnouncementEditor(item, index) {
  return `
    <article class="bc-editor-item" data-type="announcement" data-index="${index}">
      <div class="bc-item-head">
        <strong>公告 ${index + 1}</strong>
        <button class="ghost tiny" data-action="remove">删除</button>
      </div>
      <div class="bc-fields two">
        <label>标题<input class="bc-input" data-field="title" maxlength="80"
          value="${esc(item.title || '')}" placeholder="公告标题"></label>
        <label>日期<input class="bc-input" data-field="published_at" type="date"
          value="${esc(String(item.published_at || '').slice(0, 10))}"></label>
      </div>
      <div class="bc-fields three">
        <label>类型<select class="bc-input" data-field="type">
          ${boardOptions(ANNOUNCEMENT_TYPES, item.type || 'notice')}
        </select></label>
        <label>优先级<select class="bc-input" data-field="priority">
          ${boardOptions(ANNOUNCEMENT_PRIORITIES, item.priority || 'normal')}
        </select></label>
        <label>影响范围<input class="bc-input" data-field="audience" maxlength="40"
          value="${esc(item.audience || '')}" placeholder="例如：全部本科生"></label>
      </div>
      <div class="bc-fields two">
        <label>生效日期<input class="bc-input" data-field="effective_at" type="date"
          value="${esc(String(item.effective_at || '').slice(0, 10))}"></label>
        <label>失效日期<input class="bc-input" data-field="expires_at" type="date"
          value="${esc(String(item.expires_at || '').slice(0, 10))}"></label>
      </div>
      <label>正文<textarea class="ann-input bc-body" data-field="body" maxlength="3000"
        placeholder="公告正文">${esc(item.body || '')}</textarea></label>
      <label>用户需要做什么<textarea class="ann-input bc-action" data-field="action" maxlength="200"
        placeholder="例如：请暂停刷新课表，恢复后重新登录">${esc(item.action || '')}</textarea></label>
      <div class="bc-flags">
        <label class="chk-label"><input type="checkbox" data-field="enabled" ${item.enabled ? 'checked' : ''}> 显示</label>
        <label class="chk-label"><input type="checkbox" data-field="pinned" ${item.pinned ? 'checked' : ''}> 置顶</label>
      </div>
    </article>`;
}

function renderContentBoardEditors() {
  $('bcAnnouncements').innerHTML = contentBoardState.announcements
    .map(renderAnnouncementEditor).join('') ||
    '<p class="bc-empty">暂无公告，点击“新增公告”开始编辑。</p>';
  $('bcCompetitions').innerHTML = contentBoardState.competitions
    .map(renderCompetitionEditor).join('') ||
    '<p class="bc-empty">暂无竞赛，点击“新增竞赛”开始录入。</p>';
  $('bcQQName').value = contentBoardState.community.name || '';
  $('bcQQ').value = contentBoardState.community.qq || '';
  $('bcQQNote').value = contentBoardState.community.note || '';
  $('bcUpdated').textContent = contentBoardState.updated
    ? '上次修改: ' + contentBoardState.updated
    : '';
}

function bindBoardEditor(containerId, listName) {
  const container = $(containerId);
  container.addEventListener('change', (event) => {
    const field = event.target.dataset.field;
    const card = event.target.closest('[data-index]');
    if (!field || !card) return;
    const item = contentBoardState[listName][Number(card.dataset.index)];
    if (!item) return;
    item[field] = event.target.type === 'checkbox'
      ? event.target.checked
      : event.target.value;
  });
  container.addEventListener('input', (event) => {
    const field = event.target.dataset.field;
    const card = event.target.closest('[data-index]');
    if (!field || !card || event.target.type === 'checkbox') return;
    const item = contentBoardState[listName][Number(card.dataset.index)];
    if (!item) return;
    item[field] = event.target.value;
  });
  container.addEventListener('click', (event) => {
    const button = event.target.closest('[data-action="remove"]');
    const card = event.target.closest('[data-index]');
    if (!button || !card) return;
    contentBoardState[listName].splice(Number(card.dataset.index), 1);
    renderContentBoardEditors();
  });
}

bindBoardEditor('bcAnnouncements', 'announcements');
bindBoardEditor('bcCompetitions', 'competitions');

async function loadContentBoard() {
  try {
    const response = await api('/api/admin/content-board');
    if (!response.success) throw new Error(response.message || '读取失败');
    contentBoardState = normalizeBoard(response.board);
    renderContentBoardEditors();
  } catch (error) {
    alert('信息中心读取失败: ' + error.message);
  }
}

// 保留旧调用名，登录和 Tab 切换无需额外分支。
function loadAnnouncement() {
  return loadContentBoard();
}

$('bcAddAnnouncement').addEventListener('click', () => {
  contentBoardState.announcements.push({
    id: boardID('ann'),
    title: '',
    body: '',
    type: 'notice',
    priority: 'normal',
    audience: '',
    action: '',
    published_at: boardDate(),
    effective_at: '',
    expires_at: '',
    pinned: false,
    enabled: true
  });
  renderContentBoardEditors();
});

$('bcAddCompetition').addEventListener('click', () => {
  contentBoardState.competitions.push({
    id: boardID('comp'),
    title: '',
    summary: '',
    body: '',
    published_at: boardDate(),
    deadline: '',
    source_url: '',
    enabled: true
  });
  renderContentBoardEditors();
});

$('bcSave').addEventListener('click', async () => {
  contentBoardState.community = {
    name: $('bcQQName').value.trim(),
    qq: $('bcQQ').value.trim(),
    note: $('bcQQNote').value.trim()
  };
  const response = await api('/api/admin/content-board', {
    method: 'POST',
    body: JSON.stringify({ board: contentBoardState })
  });
  if (!response.success) {
    alert('保存失败: ' + (response.message || '未知错误'));
    return;
  }
  contentBoardState = normalizeBoard(response.board);
  renderContentBoardEditors();
  alert('信息中心已保存，小程序端即时生效');
});

// ============================================================
// 开屏广告
// ============================================================
let splashState = {
  enabled: false,
  button_text: '进入首页看看',
  button_target: 'schedule',
  duration_seconds: 5,
  image_path: '',
  has_image: false
};
let splashPreviewObjectUrl = '';

function renderSplashAd() {
  $('splashEnabled').checked = !!splashState.enabled;
  $('splashButtonText').value = splashState.button_text || '进入首页看看';
  $('splashPreviewEnter').textContent = splashState.button_text || '进入首页看看';
  $('splashButtonTarget').value = splashState.button_target || 'schedule';
  $('splashDuration').value = Number(splashState.duration_seconds) || 5;
  const imagePath = splashState.image_path || '';
  $('splashPreview').classList.toggle('hidden', !imagePath);
  $('splashPreviewEmpty').classList.toggle('hidden', !!imagePath);
  if (imagePath) $('splashPreview').src = imagePath;
  else $('splashPreview').removeAttribute('src');
  $('splashStatus').textContent = splashState.has_image
    ? '当前图片已保存' + (splashState.image_updated_at ? '，更新于 ' + splashState.image_updated_at : '')
    : '尚未上传图片';
  $('splashDeleteImage').disabled = !splashState.has_image;
}

async function loadSplashAd() {
  try {
    const response = await api('/api/admin/splash');
    if (!response.success) throw new Error(response.message || '读取失败');
    splashState = response.splash || splashState;
    renderSplashAd();
  } catch (error) {
    $('splashStatus').textContent = '读取失败: ' + error.message;
  }
}

$('splashImageFile').addEventListener('change', () => {
  const file = $('splashImageFile').files && $('splashImageFile').files[0];
  if (!file) return;
  if (splashPreviewObjectUrl) URL.revokeObjectURL(splashPreviewObjectUrl);
  splashPreviewObjectUrl = URL.createObjectURL(file);
  $('splashPreview').src = splashPreviewObjectUrl;
  $('splashPreview').classList.remove('hidden');
  $('splashPreviewEmpty').classList.add('hidden');
});

$('splashButtonText').addEventListener('input', () => {
  $('splashPreviewEnter').textContent = $('splashButtonText').value.trim() || '进入首页看看';
});

$('splashUploadImage').addEventListener('click', async () => {
  const file = $('splashImageFile').files && $('splashImageFile').files[0];
  if (!file) {
    alert('请先选择开屏图片');
    return;
  }
  if (!/^image\/(png|jpeg)$/.test(file.type)) {
    alert('仅支持 JPG 或 PNG 图片');
    return;
  }
  if (file.size > 6 * 1024 * 1024) {
    alert('图片不能超过 6MB');
    return;
  }
  $('splashUploadImage').disabled = true;
  $('splashStatus').textContent = '正在上传图片…';
  try {
    const response = await fetch('/api/admin/splash/image', {
      method: 'POST',
      headers: Object.assign({ 'Content-Type': file.type }, token ? { 'X-Admin-Token': token } : {}),
      body: file
    });
    if (response.status === 401) { logout(); throw new Error('未授权'); }
    const data = await response.json();
    if (!data.success) throw new Error(data.message || '上传失败');
    splashState = data.splash || splashState;
    renderSplashAd();
    alert('开屏图片已保存');
  } catch (error) {
    $('splashStatus').textContent = '上传失败: ' + error.message;
  } finally {
    $('splashUploadImage').disabled = false;
  }
});

$('splashDeleteImage').addEventListener('click', async () => {
  if (!confirm('确认删除当前开屏图片？')) return;
  try {
    const response = await api('/api/admin/splash/image', { method: 'DELETE' });
    if (!response.success) throw new Error(response.message || '删除失败');
    splashState = response.splash || splashState;
    renderSplashAd();
  } catch (error) {
    alert('删除失败: ' + error.message);
  }
});

$('splashSave').addEventListener('click', async () => {
  const duration = Number($('splashDuration').value);
  if (!Number.isInteger(duration) || duration < 3 || duration > 10) {
    alert('展示时长应为 3 到 10 秒');
    return;
  }
  try {
    const response = await api('/api/admin/splash', {
      method: 'POST',
      body: JSON.stringify({
        enabled: $('splashEnabled').checked,
        button_text: $('splashButtonText').value.trim(),
        button_target: $('splashButtonTarget').value,
        duration_seconds: duration
      })
    });
    if (!response.success) throw new Error(response.message || '保存失败');
    splashState = response.splash || splashState;
    renderSplashAd();
    alert('开屏配置已保存，小程序冷启动后生效');
  } catch (error) {
    alert('保存失败: ' + error.message);
  }
});

// ============================================================
// 校园服务
// ============================================================
const CAMPUS_CATEGORIES = [
  ['operator', '运营商套餐'],
  ['materials', '复习资料'],
  ['graduate', '保研咨询'],
  ['exam', '考研培训']
];
const CAMPUS_SCOPES = [
  ['all', '全部校区'],
  ['nanjing', '南京校区'],
  ['jiangyin', '江阴校区']
];
const CAMPUS_CONTACT_TYPES = [
  ['wechat', '微信号'],
  ['qq', 'QQ 号']
];
const CAMPUS_LEAD_STATUSES = [
  ['new', '新线索'],
  ['contacted', '已联系'],
  ['converted', '已转化'],
  ['invalid', '无效']
];

let campusServicesState = [];
let campusLeadsState = [];

function normalizeCampusService(item) {
  const normalized = Object.assign({
    id: boardID('campus'),
    category: 'graduate',
    provider_name: '',
    title: '',
    summary: '',
    details: '',
    audience: '',
    price_label: '',
    campus_scope: 'all',
    qualification_note: '',
    contact_type: 'wechat',
    contact_value: '',
    contact_note: '',
    secondary_contact_type: '',
    secondary_contact_value: '',
    offer_plans: [],
    sponsored: true,
    verified: false,
    enabled: false,
    priority: 0,
    start_date: boardDate(),
    end_date: ''
  }, item || {});
  normalized.offer_plans = (normalized.offer_plans || []).map(plan => ({
    title: String(plan && plan.title || ''),
    data_label: String(plan && plan.data_label || ''),
    broadband_label: String(plan && plan.broadband_label || ''),
    benefits: Array.isArray(plan && plan.benefits) ? plan.benefits.slice() : []
  }));
  return normalized;
}

function splitPlanBenefits(value) {
  return String(value || '').split(/[,，、]+/).map(v => v.trim()).filter(Boolean);
}

function renderOfferPlanEditor(plan, index) {
  return `
    <article class="bc-editor-item" data-plan-index="${index}">
      <div class="bc-item-head">
        <strong>${esc(plan.title || '新套餐')}</strong>
        <button class="ghost tiny" data-plan-action="remove">删除</button>
      </div>
      <div class="bc-fields three">
        <label>套餐名称<input class="bc-input" data-plan-field="title" maxlength="40"
          value="${esc(plan.title || '')}" placeholder="例如：40套餐"></label>
        <label>流量信息<input class="bc-input" data-plan-field="data_label" maxlength="80"
          value="${esc(plan.data_label || '')}" placeholder="例如：80G 全国流量"></label>
        <label>宽带信息<input class="bc-input" data-plan-field="broadband_label" maxlength="80"
          value="${esc(plan.broadband_label || '')}" placeholder="例如：宿舍宽带"></label>
      </div>
      <label>其他权益（逗号分隔）<input class="bc-input" data-plan-field="benefits" maxlength="600"
        value="${esc((plan.benefits || []).join('，'))}" placeholder="例如：20微信立减金或视频会员二选一，送100话费"></label>
    </article>`;
}

function renderOfferPlansEditor(item) {
  if (item.category !== 'operator') return '';
  const plans = item.offer_plans || [];
  return `
    <section class="bc-editor-item">
      <div class="bc-head">
        <div>
          <strong>电话卡套餐</strong>
          <span class="dim">详情页只展示这里配置的套餐信息和联系方式。</span>
        </div>
        <button class="ghost small" data-plan-action="add">新增套餐</button>
      </div>
      ${plans.map(renderOfferPlanEditor).join('') || '<p class="bc-empty">还没有配置套餐。</p>'}
    </section>`;
}

function renderCampusServiceEditor(item, index) {
  return `
    <article class="bc-editor-item" data-index="${index}">
      <div class="bc-item-head">
        <strong>${esc(item.title || '新校园服务')}</strong>
        <button class="ghost tiny" data-action="remove">删除</button>
      </div>
      <div class="bc-fields two">
        <label>服务标题<input class="bc-input" data-field="title" maxlength="120"
          value="${esc(item.title || '')}" placeholder="例如：考研数学基础咨询"></label>
        <label>商家或机构<input class="bc-input" data-field="provider_name" maxlength="100"
          value="${esc(item.provider_name || '')}" placeholder="已核验的商家名称"></label>
      </div>
      <div class="bc-fields three">
        <label>分类<select class="bc-input" data-field="category">
          ${boardOptions(CAMPUS_CATEGORIES, item.category)}
        </select></label>
        <label>校区<select class="bc-input" data-field="campus_scope">
          ${boardOptions(CAMPUS_SCOPES, item.campus_scope)}
        </select></label>
        <label>排序（-100 至 100）<input class="bc-input" data-field="priority" type="number"
          min="-100" max="100" value="${Number(item.priority) || 0}"></label>
      </div>
      <div class="bc-fields three">
        <label>开始日期<input class="bc-input" data-field="start_date" type="date"
          value="${esc(String(item.start_date || '').slice(0, 10))}"></label>
        <label>结束日期（可空）<input class="bc-input" data-field="end_date" type="date"
          value="${esc(String(item.end_date || '').slice(0, 10))}"></label>
        <label>价格说明<input class="bc-input" data-field="price_label" maxlength="100"
          value="${esc(item.price_label || '')}" placeholder="例如：99 元起 / 面议"></label>
      </div>
      ${renderOfferPlansEditor(item)}
      <div class="bc-fields two">
        <label>适用人群<input class="bc-input" data-field="audience" maxlength="120"
          value="${esc(item.audience || '')}" placeholder="例如：准备保研的大三学生"></label>
        <label>资质说明（公开）<input class="bc-input" data-field="qualification_note" maxlength="200"
          value="${esc(item.qualification_note || '')}" placeholder="例如：已核验营业执照与授权"></label>
      </div>
      <div class="bc-fields three">
        <label>第一联系类型<select class="bc-input" data-field="contact_type">
          ${boardOptions(CAMPUS_CONTACT_TYPES, item.contact_type)}
        </select></label>
        <label>第一联系方式（公开）<input class="bc-input" data-field="contact_value" maxlength="120"
          value="${esc(item.contact_value || '')}" placeholder="微信号或 QQ 号"></label>
        <label>添加提示<input class="bc-input" data-field="contact_note" maxlength="100"
          value="${esc(item.contact_note || '')}" placeholder="例如：添加请注明校园服务"></label>
      </div>
      <div class="bc-fields two">
        <label>第二联系类型（可选）<select class="bc-input" data-field="secondary_contact_type">
          <option value="" ${!item.secondary_contact_type ? 'selected' : ''}>不设置</option>
          ${boardOptions(CAMPUS_CONTACT_TYPES, item.secondary_contact_type)}
        </select></label>
        <label>第二联系方式（公开）<input class="bc-input" data-field="secondary_contact_value" maxlength="120"
          value="${esc(item.secondary_contact_value || '')}" placeholder="可再填写一个微信号或 QQ 号"></label>
      </div>
      <label>卡片摘要（最多 300 字）<textarea class="ann-input bc-action" data-field="summary" maxlength="300"
        placeholder="摘要和详情至少填写一项">${esc(item.summary || '')}</textarea></label>
      <label>${item.category === 'graduate' || item.category === 'exam' ? '咨询要点（建议每行一条）' : '服务详情'}（最多 6000 字）
        <textarea class="ann-input bc-body" data-field="details" maxlength="6000"
          placeholder="${item.category === 'graduate' || item.category === 'exam' ? '例如：\n个人背景与目标梳理\n夏令营与预推免时间规划\n院校梯度建议' : '服务内容、价格边界、有效期和售后说明'}">${esc(item.details || '')}</textarea></label>
      <div class="bc-flags">
        <label class="chk-label"><input type="checkbox" data-field="sponsored" ${item.sponsored ? 'checked' : ''}> 合作推广</label>
        <label class="chk-label"><input type="checkbox" data-field="verified" ${item.verified ? 'checked' : ''}> 已完成审核</label>
        <label class="chk-label"><input type="checkbox" data-field="enabled" ${item.enabled ? 'checked' : ''}> 上架</label>
      </div>
    </article>`;
}

function renderCampusServices() {
  $('campusServiceList').innerHTML = campusServicesState
    .map(renderCampusServiceEditor).join('') ||
    '<p class="bc-empty">暂无校园服务，点击“新增服务”开始录入。</p>';
}

function bindCampusServiceEditor() {
  const container = $('campusServiceList');
  const update = (event) => {
    const field = event.target.dataset.field;
    const card = event.target.closest('[data-index]');
    if (!field || !card) return;
    const item = campusServicesState[Number(card.dataset.index)];
    if (!item) return;
    if (event.target.type === 'checkbox') {
      item[field] = event.target.checked;
    } else if (event.target.type === 'number') {
      item[field] = Number(event.target.value) || 0;
    } else {
      item[field] = event.target.value;
    }
    if (field === 'category') renderCampusServices();
  };
  const updatePlan = (event) => {
    const field = event.target.dataset.planField;
    const planCard = event.target.closest('[data-plan-index]');
    const serviceCard = event.target.closest('[data-index]');
    if (!field || !planCard || !serviceCard) return;
    const item = campusServicesState[Number(serviceCard.dataset.index)];
    const plan = item && item.offer_plans[Number(planCard.dataset.planIndex)];
    if (!plan) return;
    if (field === 'benefits') plan.benefits = splitPlanBenefits(event.target.value);
    else plan[field] = event.target.value;
  };
  container.addEventListener('input', update);
  container.addEventListener('change', update);
  container.addEventListener('input', updatePlan);
  container.addEventListener('change', updatePlan);
  container.addEventListener('click', (event) => {
    const planButton = event.target.closest('[data-plan-action]');
    const serviceCard = event.target.closest('[data-index]');
    if (planButton && serviceCard) {
      const item = campusServicesState[Number(serviceCard.dataset.index)];
      if (!item) return;
      if (!Array.isArray(item.offer_plans)) item.offer_plans = [];
      if (planButton.dataset.planAction === 'add') {
        item.offer_plans.push({ title: '', data_label: '', broadband_label: '宿舍宽带', benefits: [] });
        renderCampusServices();
      } else if (planButton.dataset.planAction === 'remove') {
        const planCard = event.target.closest('[data-plan-index]');
        if (!planCard) return;
        item.offer_plans.splice(Number(planCard.dataset.planIndex), 1);
        renderCampusServices();
      }
      return;
    }
    const button = event.target.closest('[data-action="remove"]');
    if (!button || !serviceCard || !confirm('删除这条校园服务？保存后生效。')) return;
    campusServicesState.splice(Number(serviceCard.dataset.index), 1);
    renderCampusServices();
  });
}

async function loadCampusServices() {
  try {
    const response = await api('/api/admin/campus-services');
    if (!response.success) throw new Error(response.message || '读取失败');
    campusServicesState = (response.services || []).map(normalizeCampusService);
    renderCampusServices();
  } catch (error) {
    alert('校园服务读取失败: ' + error.message);
  }
}

$('campusAddService').addEventListener('click', () => {
  campusServicesState.unshift(normalizeCampusService({}));
  renderCampusServices();
});

$('campusSaveServices').addEventListener('click', async () => {
  const button = $('campusSaveServices');
  button.disabled = true;
  try {
    const services = campusServicesState.map(item => Object.assign({}, item, {
      offer_plans: item.category === 'operator' ? (item.offer_plans || []) : []
    }));
    const response = await api('/api/admin/campus-services', {
      method: 'POST',
      body: JSON.stringify({ services })
    });
    if (!response.success) throw new Error(response.message || '保存失败');
    campusServicesState = (response.services || []).map(normalizeCampusService);
    renderCampusServices();
    $('campusServicesStatus').textContent = '已保存 ' + new Date().toLocaleString('zh-CN');
  } catch (error) {
    alert('校园服务保存失败: ' + error.message);
  } finally {
    button.disabled = false;
  }
});

// ============================================================
// 复习资料库
// ============================================================
let campusMaterialsState = [];
let campusMaterialContactState = {
  wechat: '',
  qq: '',
  contact_note: '添加微信或 QQ 联系'
};
let campusMaterialSearch = '';

function normalizeCampusMaterial(item) {
  const legacyPrice = Number(item && item.price_cents) || 0;
  const originalPrice = item && item.original_price_cents !== undefined
    ? Number(item.original_price_cents) || 0
    : legacyPrice;
  const discountPrice = item && item.discount_price_cents !== undefined
    ? Number(item.discount_price_cents) || 0
    : legacyPrice;
  return {
    id: String(item && item.id || boardID('mat')),
    name: String(item && item.name || ''),
    description: String(item && item.description || ''),
    price_cents: discountPrice || originalPrice,
    original_price_cents: originalPrice,
    discount_price_cents: discountPrice,
    enabled: item && item.enabled !== undefined ? !!item.enabled : true,
    sort_order: Number(item && item.sort_order) || 0,
    college_tags: Array.isArray(item && item.college_tags) ? item.college_tags.slice() : [],
    major_tags: Array.isArray(item && item.major_tags) ? item.major_tags.slice() : []
  };
}

function splitMaterialTags(value) {
  return String(value || '').split(/[,，、]+/).map(v => v.trim()).filter(Boolean);
}

function renderCampusMaterialEditor(item, index) {
  return `
    <article class="bc-editor-item" data-material-index="${index}">
      <div class="bc-item-head">
        <strong>${esc(item.name || '新资料')}</strong>
        <button class="ghost tiny" data-material-action="remove">删除</button>
      </div>
      <div class="bc-fields three">
        <label>资料名称<input class="bc-input" data-material-field="name" maxlength="120"
          value="${esc(item.name || '')}" placeholder="例如：数字信号处理"></label>
        <label>原价（元）<input class="bc-input" data-material-field="original_price" type="number" min="0" max="100000" step="0.01"
          value="${(Number(item.original_price_cents) / 100).toFixed(2)}"></label>
        <label>折扣价（元）<input class="bc-input" data-material-field="discount_price" type="number" min="0" max="100000" step="0.01"
          value="${(Number(item.discount_price_cents) / 100).toFixed(2)}"></label>
      </div>
      <div class="bc-fields two">
        <label>学院标签（逗号分隔）<input class="bc-input" data-material-field="college_tags" maxlength="300"
          value="${esc((item.college_tags || []).join('，'))}" placeholder="自动化学院，计算机学院"></label>
        <label>专业标签（逗号分隔）<input class="bc-input" data-material-field="major_tags" maxlength="300"
          value="${esc((item.major_tags || []).join('，'))}" placeholder="自动化类，电子信息类"></label>
      </div>
      <div class="bc-fields two">
        <label>排序<input class="bc-input" data-material-field="sort_order" type="number"
          min="-10000" max="10000" value="${Number(item.sort_order) || 0}"></label>
        <label class="chk-label"><input type="checkbox" data-material-field="enabled" ${item.enabled ? 'checked' : ''}> 启用</label>
      </div>
      <label>资料说明（可选）<textarea class="ann-input bc-action" data-material-field="description" maxlength="1000"
        placeholder="例如：包含试卷与答案解析">${esc(item.description || '')}</textarea></label>
    </article>`;
}

function renderCampusMaterials() {
  const query = campusMaterialSearch.toLowerCase();
  const visible = campusMaterialsState
    .map((item, index) => ({ item, index }))
    .filter(({ item }) => !query || item.name.toLowerCase().indexOf(query) >= 0);
  $('campusMaterialList').innerHTML = visible
    .map(({ item, index }) => renderCampusMaterialEditor(item, index)).join('') ||
    '<p class="bc-empty">没有匹配的复习资料。</p>';
  $('campusMaterialCount').value = `${visible.length} / ${campusMaterialsState.length}`;
}

function bindCampusMaterialEditor() {
  const container = $('campusMaterialList');
  const update = (event) => {
    const field = event.target.dataset.materialField;
    const card = event.target.closest('[data-material-index]');
    if (!field || !card) return;
    const item = campusMaterialsState[Number(card.dataset.materialIndex)];
    if (!item) return;
    if (field === 'original_price') {
      item.original_price_cents = Math.max(0, Math.round((Number(event.target.value) || 0) * 100));
      item.price_cents = item.discount_price_cents || item.original_price_cents;
    } else if (field === 'discount_price') {
      item.discount_price_cents = Math.max(0, Math.round((Number(event.target.value) || 0) * 100));
      item.price_cents = item.discount_price_cents || item.original_price_cents;
    } else if (field === 'enabled') {
      item.enabled = !!event.target.checked;
    } else if (field === 'sort_order') {
      item.sort_order = Number(event.target.value) || 0;
    } else if (field === 'college_tags' || field === 'major_tags') {
      item[field] = splitMaterialTags(event.target.value);
    } else {
      item[field] = event.target.value;
    }
  };
  container.addEventListener('input', update);
  container.addEventListener('change', update);
  container.addEventListener('click', (event) => {
    const button = event.target.closest('[data-material-action="remove"]');
    const card = event.target.closest('[data-material-index]');
    if (!button || !card || !confirm('删除这份复习资料？保存后生效。')) return;
    campusMaterialsState.splice(Number(card.dataset.materialIndex), 1);
    renderCampusMaterials();
  });
}

async function loadCampusMaterials() {
  try {
    const response = await api('/api/admin/campus-materials');
    if (!response.success) throw new Error(response.message || '读取失败');
    campusMaterialsState = (response.materials || []).map(normalizeCampusMaterial);
    campusMaterialContactState = Object.assign(campusMaterialContactState, response.contact || {});
    $('campusMaterialWechat').value = campusMaterialContactState.wechat || '';
    $('campusMaterialQQ').value = campusMaterialContactState.qq || '';
    $('campusMaterialContactNote').value = campusMaterialContactState.contact_note || '';
    renderCampusMaterials();
  } catch (error) {
    alert('复习资料读取失败: ' + error.message);
  }
}

$('campusAddMaterial').addEventListener('click', () => {
  campusMaterialsState.unshift(normalizeCampusMaterial({
    sort_order: campusMaterialsState.length ? campusMaterialsState[0].sort_order + 1 : 0
  }));
  renderCampusMaterials();
});

$('campusMaterialSearch').addEventListener('input', (event) => {
  campusMaterialSearch = String(event.target.value || '').trim();
  renderCampusMaterials();
});

$('campusSaveMaterials').addEventListener('click', async () => {
  const button = $('campusSaveMaterials');
  button.disabled = true;
  try {
    const response = await api('/api/admin/campus-materials', {
      method: 'POST',
      body: JSON.stringify({ materials: campusMaterialsState })
    });
    if (!response.success) throw new Error(response.message || '保存失败');
    campusMaterialsState = (response.materials || []).map(normalizeCampusMaterial);
    renderCampusMaterials();
    loadCampusMaterials();
    $('campusMaterialsStatus').textContent = '已保存 ' + new Date().toLocaleString('zh-CN');
  } catch (error) {
    alert('复习资料保存失败: ' + error.message);
  } finally {
    button.disabled = false;
  }
});

$('campusSaveMaterialContact').addEventListener('click', async () => {
  const button = $('campusSaveMaterialContact');
  button.disabled = true;
  try {
    const payload = {
      wechat: $('campusMaterialWechat').value.trim(),
      qq: $('campusMaterialQQ').value.trim(),
      contact_note: $('campusMaterialContactNote').value.trim()
    };
    const response = await api('/api/admin/campus-material-contact', {
      method: 'POST',
      body: JSON.stringify(payload)
    });
    if (!response.success) throw new Error(response.message || '保存失败');
    campusMaterialContactState = response.contact || payload;
    $('campusMaterialContactStatus').textContent = '已保存 ' + new Date().toLocaleString('zh-CN');
  } catch (error) {
    alert('复习资料联系方式保存失败: ' + error.message);
  } finally {
    button.disabled = false;
  }
});

bindCampusMaterialEditor();

function campusLeadStatusOptions(selected) {
  return CAMPUS_LEAD_STATUSES.map(([value, label]) =>
    `<option value="${value}" ${value === selected ? 'selected' : ''}>${label}</option>`
  ).join('');
}

function renderCampusLeads() {
  const box = $('campusLeadList');
  if (!campusLeadsState.length) {
    box.innerHTML = '<p class="bc-empty">暂无咨询线索。</p>';
    return;
  }
  box.innerHTML = campusLeadsState.map(item => `
    <div class="campus-lead-row" data-lead-id="${item.id}">
      <div class="campus-lead-main">
        <strong>${esc(item.service_title || item.service_id)}</strong>
        <span>${esc(item.provider_name || '未知商家')} · ${esc(item.contact_type === 'phone' ? '手机号' : '微信号')}</span>
        <b class="campus-lead-contact">${esc(item.contact_mask)}</b>
      </div>
      <div class="campus-lead-note">${esc(item.note || '无补充说明')}</div>
      <div class="campus-lead-meta">
        <span>${esc(item.created_at || '-')}</span>
        <span>到期 ${esc(item.expires_at || '-')}</span>
      </div>
      <div class="campus-lead-actions">
        <select class="bc-input campus-lead-status">${campusLeadStatusOptions(item.status)}</select>
        <input class="bc-input campus-lead-admin-note" maxlength="300"
          value="${esc(item.admin_note || '')}" placeholder="跟进备注">
        <button class="ghost tiny campus-lead-reveal">查看联系方式</button>
        <button class="ghost tiny campus-lead-save">保存状态</button>
      </div>
    </div>`).join('');
}

function readyCampusLeadRow(button) {
  const row = button.closest('[data-lead-id]');
  if (!row) return null;
  return {
    row,
    id: Number(row.dataset.leadId),
    status: row.querySelector('.campus-lead-status').value,
    note: row.querySelector('.campus-lead-admin-note').value.trim()
  };
}

$('campusLeadList').addEventListener('click', async (event) => {
  const button = event.target.closest('button');
  if (!button) return;
  const current = readyCampusLeadRow(button);
  if (!current || !current.id) return;
  button.disabled = true;
  try {
    if (button.classList.contains('campus-lead-reveal')) {
      const response = await api(`/api/admin/campus-service-leads/${current.id}/reveal`, { method: 'POST' });
      if (!response.success) throw new Error(response.message || '读取失败');
      current.row.querySelector('.campus-lead-contact').textContent = response.contact;
      button.textContent = '已显示';
      return;
    }
    if (button.classList.contains('campus-lead-save')) {
      const response = await api(`/api/admin/campus-service-leads/${current.id}/status`, {
        method: 'POST',
        body: JSON.stringify({ status: current.status, admin_note: current.note })
      });
      if (!response.success) throw new Error(response.message || '保存失败');
      button.textContent = '已保存';
      setTimeout(() => { button.textContent = '保存状态'; }, 1200);
    }
  } catch (error) {
    alert(error.message);
  } finally {
    button.disabled = false;
  }
});

async function loadCampusServiceLeads() {
  try {
    const status = $('campusLeadStatus').value;
    const response = await api('/api/admin/campus-service-leads' + (status ? '?status=' + encodeURIComponent(status) : ''));
    if (!response.success) throw new Error(response.message || '读取失败');
    campusLeadsState = response.leads || [];
    renderCampusLeads();
  } catch (error) {
    alert('咨询线索读取失败: ' + error.message);
  }
}

$('campusLeadStatus').addEventListener('change', loadCampusServiceLeads);
$('campusRefreshLeads').addEventListener('click', loadCampusServiceLeads);
bindCampusServiceEditor();

// ============================================================
// 问题反馈管理
// ============================================================
async function loadFreeclassAccount() {
  try {
    const r = await api('/api/admin/freeclass-account');
    if (!r.success) return;
    $('fcSid').value = r.sid || '';
    if (r.has_password) {
      $('fcStatus').textContent = '密码已配置' + (r.updated ? '（更新于 ' + r.updated + '）' : '');
      $('fcStatus').style.color = '';
    } else {
      $('fcStatus').textContent = '⚠️ 尚未配置密码：空教室查询会失败，请填写智慧理工密码后保存';
      $('fcStatus').style.color = '#e67e22';
    }
  } catch (e) {}
}

// ============================================================
// 小程序使用统计
// ============================================================
function fmtDuration(seconds) {
  const sec = Math.max(0, Number(seconds) || 0);
  if (sec < 60) return sec + '秒';
  if (sec < 3600) return Math.floor(sec / 60) + '分' + (sec % 60) + '秒';
  return Math.floor(sec / 3600) + '时' + Math.floor(sec % 3600 / 60) + '分';
}

function renderSimpleBars(el, rows, valueKey, labelKey, color) {
  const values = rows || [];
  const max = Math.max(1, ...values.map(x => Number(x[valueKey]) || 0));
  el.innerHTML = values.length ? values.map(x => `
    <div class="bar-col" title="${esc(x[labelKey])}: ${Number(x[valueKey]) || 0}">
      <div class="bar-val">${Number(x[valueKey]) || 0}</div>
      <div class="bar" style="height:${Math.max(2, Math.round((Number(x[valueKey]) || 0) / max * 115))}px;background:${color}"></div>
      <div class="bar-lbl">${esc(x[labelKey])}</div>
    </div>`).join('') : '<p class="dim center">暂无统计数据</p>';
}

function fmtAnalyticsInt(value) {
  return Number(value || 0).toLocaleString('zh-CN');
}

function fmtAnalyticsRate(value) {
  if (value === null || value === undefined || value === '') return '--';
  return Number(value).toFixed(1) + '%';
}

function renderAnalyticsList(el, rows, nameFn, valueFn, headers, gridClass) {
  if (!rows || !rows.length) {
    el.innerHTML = '<div class="center dim">暂无数据</div>';
    return;
  }
  const names = headers || ['名称', '次数', '用户', '说明'];
  const rowClass = 'analytics-row' + (gridClass ? ' ' + gridClass : '');
  el.innerHTML = `<div class="${rowClass} head">`
    + names.map((name, index) => `<span class="${index ? 'analytics-value' : 'analytics-name'}">${esc(name)}</span>`).join('')
    + '</div>'
    + rows.map(row => {
      const values = valueFn(row);
      return `<div class="${rowClass}">`
        + `<span class="analytics-name" title="${esc(nameFn(row))}">${esc(nameFn(row))}</span>`
        + values.map(v => `<span class="analytics-value">${esc(v)}</span>`).join('')
        + '</div>';
    }).join('');
}

async function loadAnalytics(force) {
  const days = Number($('analyticsDays').value) || 30;
  try {
    const r = await api('/api/admin/analytics?days=' + days + (force ? '&refresh=1' : ''));
    if (!r.success) return;
    const o = r.overview || {};
    $('analyticsStats').innerHTML = `
      <div class="stat-card"><div class="num">${o.dau || 0}</div><div class="lbl">今日 DAU</div></div>
      <div class="stat-card"><div class="num">${o.new_users_today || 0}</div><div class="lbl">今日新增</div></div>
      <div class="stat-card"><div class="num">${o.wau || 0}</div><div class="lbl">WAU</div></div>
      <div class="stat-card"><div class="num">${o.mau || 0}</div><div class="lbl">MAU</div></div>
      <div class="stat-card"><div class="num">${o.opens_today || 0}</div><div class="lbl">今日打开</div></div>
      <div class="stat-card"><div class="num">${o.sessions_today || 0}</div><div class="lbl">今日会话</div></div>
      <div class="stat-card"><div class="num">${fmtDuration(o.avg_seconds_today)}</div><div class="lbl">人均时长</div></div>
      <div class="stat-card"><div class="num">${o.total_users || 0}</div><div class="lbl">累计统计用户</div></div>`;

    renderSimpleBars($('dauTrendChart'), (r.trend || []).slice(-30),
      'dau', 'date', 'linear-gradient(180deg,#7c6be8,#5ad0a8)');
    const hourly = Object.entries(r.hourly || {}).map(([hour, value]) => ({
      hour: String(hour).padStart(2, '0'),
      value
    }));
    renderSimpleBars($('hourlyChart'), hourly, 'value', 'hour',
      'linear-gradient(180deg,#5ad0a8,#2fa882)');

    const ret = r.retention || {};
    $('retentionGrid').innerHTML = ['d1', 'd7', 'd30'].map(key => {
      const item = ret[key] || {};
      return `<div class="retention-item">
        <strong>${item.rate || 0}%</strong>
        <span>${key.toUpperCase()} · ${item.retained || 0}/${item.eligible || 0}</span>
      </div>`;
    }).join('');

    renderAnalyticsList($('pageRanking'), r.pages || [],
      x => x.page,
      x => [
        fmtAnalyticsInt(x.events),
        fmtAnalyticsInt(x.users),
        (Number(x.events || 0) / Math.max(1, Number(x.users || 0))).toFixed(1)
      ],
      ['名称', '次数', '用户', '人均次数']);
    renderAnalyticsList($('featureRanking'), r.features || [],
      x => x.feature,
      x => [
        fmtAnalyticsInt(x.events),
        fmtAnalyticsInt(x.users),
        (Number(x.events || 0) / Math.max(1, Number(x.users || 0))).toFixed(1)
      ],
      ['名称', '次数', '用户', '人均次数']);
    renderAnalyticsList($('slotRanking'), r.slots || [],
      x => x.slot_id + (x.ad_type && x.ad_type !== '未指定' ? ' · ' + x.ad_type : ''),
      x => [
        fmtAnalyticsInt(x.visible_count),
        fmtAnalyticsInt(x.users),
        Number(x.visible_per_user || 0).toFixed(1),
        Number(x.avg_visible_seconds || 0).toFixed(1) + '秒',
        fmtAnalyticsRate(x.fill_rate),
        fmtAnalyticsRate(x.ctr)
      ],
      ['槽位', '有效曝光', '用户', '人均曝光', '平均时长', '填充率', '点击率'],
      'slot-grid');
  } catch (e) {}
}

$('refreshAnalyticsBtn').addEventListener('click', () => loadAnalytics(true));
$('analyticsDays').addEventListener('change', () => loadAnalytics(true));

function fmtEpoch(sec) {
  const n = Number(sec) || 0;
  if (!n) return '-';
  const d = new Date(n * 1000);
  const p = x => String(x).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} `
    + `${p(d.getHours())}:${p(d.getMinutes())}`;
}

function stopAuditPoll() {
  if (auditPollTimer) {
    clearInterval(auditPollTimer);
    auditPollTimer = null;
  }
}

function startAuditPoll() {
  if (!auditPollTimer) auditPollTimer = setInterval(loadAuditStatus, 2000);
}

async function loadAuditStatus() {
  const btn = $('auditSyncBtn');
  try {
    const r = await api('/api/admin/audit-status');
    if (!r.success) return;
    $('auditSemester').textContent = r.semester || '-';
    $('auditCount').textContent = Number(r.course_count || 0).toLocaleString();
    $('auditUpdated').textContent = fmtEpoch(r.updated_at);
    $('auditState').textContent = r.running
      ? '刷新中'
      : (r.empty ? '目录为空' : (r.needs_refresh ? '等待刷新' : '已就绪'));
    $('auditState').className = r.running
      ? 'audit-running'
      : (r.empty || r.db_error ? 'audit-error' : 'audit-ready');

    const parts = [];
    if (r.db_error) parts.push('数据库异常: ' + r.db_error);
    if (r.last_success === true) {
      parts.push('上次同步成功，写入 ' + Number(r.last_count || 0).toLocaleString() + ' 条');
    } else if (r.last_success === false) {
      parts.push('上次同步失败: ' + (r.last_error || '未知错误'));
    } else if (r.empty) {
      parts.push('尚无可用课程，请点击右侧按钮立即刷新');
    }
    $('auditMessage').textContent = parts.join('；');
    $('auditHint').textContent = r.running ? '后台抓取中，页面会自动更新' : '';
    btn.disabled = !!r.running;
    btn.textContent = r.running ? '正在刷新…' : '立即刷新蹭课目录';
    if (r.running) startAuditPoll();
    else stopAuditPoll();
  } catch (e) {
    stopAuditPoll();
    $('auditMessage').textContent = '状态读取失败，可稍后重试或刷新页面';
    btn.disabled = false;
    btn.textContent = '立即刷新蹭课目录';
  }
}

async function deleteSession(studentId) {
  if (!confirm('确认删除该登录会话？仅删除应用会话，不删除教务 Cookie、密码或业务数据。')) return;
  try {
    const r = await api('/api/admin/sessions/' + encodeURIComponent(studentId), { method: 'DELETE' });
    if (!r.success) throw new Error(r.message || '删除失败');
    await loadSessions();
  } catch (e) {
    alert(e.message || '删除失败');
  }
}

function stopMentorPoll() {
  if (mentorPollTimer) {
    clearInterval(mentorPollTimer);
    mentorPollTimer = null;
  }
}

function startMentorPoll() {
  if (!mentorPollTimer) mentorPollTimer = setInterval(loadMentorStatus, 3000);
}

async function loadMentorStatus() {
  const syncBtn = $('mentorSyncBtn');
  const forceBtn = $('mentorForceSyncBtn');
  if (!syncBtn || !forceBtn) return;
  try {
    const r = await api('/api/admin/mentors/status');
    if (!r.success) return;
    $('mentorCount').textContent = Number(r.total || 0).toLocaleString();
    $('mentorMentorCount').textContent = Number(r.mentor_count || 0).toLocaleString();
    $('mentorUpdated').textContent = fmtEpoch(r.updated_at);
    $('mentorState').textContent = r.running
      ? '同步中'
      : (r.empty ? '目录为空' : (r.stale ? '等待同步' : '已就绪'));
    $('mentorState').className = r.running
      ? 'audit-running'
      : (r.empty || r.last_error ? 'audit-error' : 'audit-ready');
    const parts = [];
    if (r.last_success === true) {
      parts.push(`上次同步成功，写入 ${Number(r.last_count || 0).toLocaleString()} 条`);
      if (r.last_failed_details) parts.push(`${r.last_failed_details} 条详情失败`);
    } else if (r.last_success === false) {
      parts.push('上次同步失败: ' + (r.last_error || '未知错误'));
    } else if (r.empty) {
      parts.push('尚无导师目录，请先执行同步');
    }
    if (r.last_warning) parts.push(r.last_warning);
    $('mentorMessage').textContent = parts.join('；');
    $('mentorHint').textContent = r.running ? '后台抓取中，页面会自动更新' : '';
    syncBtn.disabled = !!r.running;
    forceBtn.disabled = !!r.running;
    syncBtn.textContent = r.running ? '正在同步…' : '立即增量同步';
    forceBtn.textContent = r.running ? '正在同步…' : '强制全量同步';
    if (r.running) startMentorPoll();
    else stopMentorPoll();
  } catch (e) {
    stopMentorPoll();
    $('mentorMessage').textContent = '状态读取失败，可稍后重试或刷新页面';
    syncBtn.disabled = false;
    forceBtn.disabled = false;
  }
}

async function startMentorSync(force) {
  const syncBtn = $('mentorSyncBtn');
  const forceBtn = $('mentorForceSyncBtn');
  if (force && !confirm('强制全量同步会重新抓取约 4000 位教师的详情，可能持续数分钟。确认开始？')) return;
  syncBtn.disabled = true;
  forceBtn.disabled = true;
  const active = force ? forceBtn : syncBtn;
  active.textContent = '正在启动…';
  try {
    const r = await api('/api/admin/mentors/sync', {
      method: 'POST',
      body: JSON.stringify({ force: !!force })
    });
    $('mentorMessage').textContent = r.message || '同步任务已提交';
    await loadMentorStatus();
    if (r.started) startMentorPoll();
  } catch (e) {
    $('mentorMessage').textContent = '启动失败，请查看服务端日志';
    syncBtn.disabled = false;
    forceBtn.disabled = false;
  }
}

$('mentorSyncBtn').addEventListener('click', () => startMentorSync(false));
$('mentorForceSyncBtn').addEventListener('click', () => startMentorSync(true));
$('fcSave').addEventListener('click', async () => {
  const sid = $('fcSid').value.trim();
  const password = $('fcPwd').value.trim();
  if (!sid && !password) {
    alert('请填写学号或密码');
    return;
  }
  const r = await api('/api/admin/freeclass-account', {
    method: 'POST',
    body: JSON.stringify({ sid, password })
  });
  if (r.success) {
    $('fcPwd').value = '';
    loadFreeclassAccount();
    alert('已保存。空教室缓存会在下次大节刷新时生效。');
  } else {
    alert('保存失败: ' + (r.message || '未知错误'));
  }
});

$('auditSyncBtn').addEventListener('click', async () => {
  const btn = $('auditSyncBtn');
  btn.disabled = true;
  btn.textContent = '正在启动…';
  try {
    const r = await api('/api/admin/audit-sync', { method: 'POST' });
    $('auditMessage').textContent = r.message || '刷新任务已提交';
    if (r.status) {
      $('auditState').textContent = r.status.running ? '刷新中' : '等待刷新';
    }
    await loadAuditStatus();
    if (r.started) startAuditPoll();
  } catch (e) {
    $('auditMessage').textContent = '启动失败，请查看服务端日志';
    btn.disabled = false;
    btn.textContent = '立即刷新蹭课目录';
  }
});

const FEEDBACK_TYPES = { suggest: '功能建议', bug: '问题/Bug', other: '其他' };
async function loadFeedback() {
  try {
    const status = $('feedbackStatus').value;
    const r = await api('/api/admin/feedback' + (status ? '?status=' + status : ''));
    if (!r.success) return;
    const box = $('feedbackList');
    if (!r.feedback || !r.feedback.length) {
      box.innerHTML = '<p class="dim center">暂无反馈</p>';
      return;
    }
    box.innerHTML = r.feedback.map(f => `
      <div class="board-row ${f.status === 'done' ? 'fb-done' : ''}">
        <div class="board-meta">
          <span class="mono">${esc(f.student_id)}</span>
          <span>${esc(f.student_name || '')}</span>
          <span class="dim">${esc(f.created_at || '')} · ${esc(FEEDBACK_TYPES[f.type] || f.type)}</span>
        </div>
        <div>
          <div class="board-content">${esc(f.content)}</div>
        </div>
        <div class="fb-actions">
          <span class="fb-status ${f.status}">${f.status === 'done' ? '已处理' : '待处理'}</span>
          <button class="ghost small fb-toggle" data-id="${f.id}"
                  data-status="${f.status === 'done' ? 'pending' : 'done'}">${f.status === 'done' ? '标记待处理' : '标记已处理'}</button>
          <button class="ghost small fb-del" data-id="${f.id}">删除</button>
        </div>
        ${f.reply ? `
        <div class="fb-reply">
          <div class="fb-reply-head">
            <span class="fb-reply-tag">我的回复</span>
            <span class="dim">${esc(f.replied_at || '')}</span>
            <span class="${f.reply_read ? 'fb-read-tag' : 'fb-unread-tag'}">${f.reply_read ? '用户已读' : '用户未读'}</span>
          </div>
          <div class="fb-reply-text">${esc(f.reply)}</div>
        </div>` : ''}
        <div class="fb-reply-box">
          <textarea class="fb-reply-input" data-id="${f.id}" rows="2" maxlength="500"
                    placeholder="回复该用户（保存后用户在小程序「我的反馈」可见）">${esc(f.reply || '')}</textarea>
          <button class="ghost small fb-reply-save" data-id="${f.id}">${f.reply ? '更新回复' : '回复'}</button>
        </div>
      </div>`).join('');
    box.querySelectorAll('.fb-reply-save').forEach(btn => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        const id = btn.dataset.id;
        const ta = box.querySelector('.fb-reply-input[data-id="' + id + '"]');
        const text = ta ? ta.value.trim() : '';
        if (!text && !confirm('回复内容为空，确认撤销这条回复？')) return;
        btn.disabled = true;
        const r2 = await api('/api/admin/feedback/' + id + '/reply', {
          method: 'POST',
          body: JSON.stringify({ reply: text })
        });
        btn.disabled = false;
        if (r2.success) loadFeedback();
        else alert(r2.message || '回复失败');
      });
    });
    box.querySelectorAll('.fb-toggle').forEach(btn => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        const r2 = await api('/api/admin/feedback/' + btn.dataset.id, {
          method: 'POST',
          body: JSON.stringify({ status: btn.dataset.status })
        });
        if (r2.success) loadFeedback();
      });
    });
    box.querySelectorAll('.fb-del').forEach(btn => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        if (!confirm('确认删除这条反馈？')) return;
        const r2 = await api('/api/admin/feedback/' + btn.dataset.id, { method: 'DELETE' });
        if (r2.success) loadFeedback();
      });
    });
  } catch (e) {}
}
$('refreshFeedbackBtn').addEventListener('click', loadFeedback);
$('feedbackStatus').addEventListener('change', loadFeedback);

// ============================================================
// 启动
// ============================================================
checkLogin();
// 手动刷新: 传 refresh=1 强制后端跳过缓存重算; 在线会话每 10 秒自动轮询(轻量)
$('refreshSummaryBtn').addEventListener('click', () => loadSummary(true));
$('refreshUsersBtn').addEventListener('click', () => loadUsers(true));
$('refreshSessionsBtn').addEventListener('click', loadSessions);
$('refreshStatsBtn').addEventListener('click', () => loadGradeStats(true));
setInterval(loadSessions, 10000);   // 在线会话自动刷新
