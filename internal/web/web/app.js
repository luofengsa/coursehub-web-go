/* CourseHub Web SPA — 零依赖原生 JS */
const API = '';
let current = 'dashboard';
let selectedAccount = localStorage.getItem('ch-account')||'';
let ACCOUNTS = [];   // [{slug,name,...}]
const PLATS = [['zhs','智慧树'],['icve','智慧职教'],['chaoxing','学习通']];
const platLabel = k => (PLATS.find(p=>p[0]===k)||[k,k])[1];
const platOptions = (sel='') => `<option value="" ${sel===''?'selected':''}>全部平台</option>`+PLATS.map(([v,n])=>`<option value="${v}" ${v===sel?'selected':''}>${n}</option>`).join('');
async function loadAccounts(){ const d=await api('/api/accounts'); ACCOUNTS=d.items||[]; return ACCOUNTS; }
const accountOptions = (withAll=false) => (withAll?`<option value="">全部账号</option>`:'')+ACCOUNTS.map(a=>`<option value="${esc(a.slug)}" ${a.slug===selectedAccount?'selected':''}>${esc(a.name)}</option>`).join('');
function setAccount(v){
  selectedAccount=v; localStorage.setItem('ch-account',v);
  // 同步到所有页面级选择，保证进入课程/作业等页默认跟随全局账号
  for(const k of ['courses','homework']) window['pageAccount_'+k]=v;
  refresh();
}
const PAGES = [
  ['dashboard','总览','⌂','一切从这里开始，掌握全局'],
  ['platforms','平台登录','◉','所有账号的三平台登录状态与入口'],
  ['courses','课程','▤','三平台课程与章节进度'],
  ['homework','作业','✓','扫描、勾选、提交作业'],
  ['tasks','队列池','⇄','任务队列与并发控制'],
  ['proxies','代理池','⇢','代理节点与健康检查'],
  ['schedules','计划任务','◷','定时与周期任务'],
  ['activity','任务动态','◈','所有账号的刷课与作业动态'],
  ['settings','设置','⚙','答题来源与刷课参数'],
  ['manual','手动题库','✎','预置题目答案'],
  ['bankcache','题库缓存','▦','查看已缓存的题目答案'],
  ['logs','日志','≡','运行记录'],
];

/** 页面级账号选择：默认跟随全局账号（''=未指定），可在页面内临时覆盖 */
function accountPicker(page, onchange){
  const cur=pageAcc(page); // 默认「全部账号」，与加载逻辑一致
  return `<div class="card" style="margin-bottom:16px;border-left:3px solid var(--hi)">
    <div class="row wrap" style="gap:10px">
      <b>选择账号</b>
      <select id="ap_${esc(page)}" style="min-width:240px;padding:8px 12px;font-size:15px" onchange="window[${js('pageAccount_'+page)}]=this.value;${onchange}()">
        <option value="" ${cur===''?'selected':''}>全部账号</option>
        ${ACCOUNTS.map(a=>`<option value="${esc(a.slug)}" ${a.slug===cur?'selected':''}>${esc(a.name)}</option>`).join('')}
      </select>
      <span class="small muted">默认跟随右上角全局账号；选具体账号只看该账号</span>
    </div></div>`;
}
function pageAcc(page){
  // 课程/作业页默认按「全部账号」聚合，只有用户显式选了具体账号才返回该 slug。
  // 之前回退到 selectedAccount（右上角全局账号）会导致默认只查单个账号、缓存空时显示"没有课程"。
  if(Object.prototype.hasOwnProperty.call(window,'pageAccount_'+page)) return window['pageAccount_'+page];
  return '';
}
/** 状态保留：把每页筛选值存 localStorage，切页面回来恢复 */
function saveFilter(name, value){ try{ localStorage.setItem('ch-filter-'+name, value); }catch(e){} }
function getFilter(name, def){ try{ const v=localStorage.getItem('ch-filter-'+name); return v===null?def:v; }catch(e){return def} }

const $ = id => document.getElementById(id);
const esc = s => String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
// js：把值安全地嵌入 inline onclick/onchange 的 JS 字符串上下文。
const js = v => JSON.stringify(String(v??'')).replace(/</g,'\\u003c').replace(/>/g,'\\u003e').replace(/&/g,'\\u0026').replace(/"/g,'&quot;');
async function api(path, opts){
  try{
    const r = await fetch(API+path, opts);
    const body = await r.text();
    let data;
    try{ data = body ? JSON.parse(body) : {}; }
    catch(e){ throw new Error('响应不是 JSON（HTTP '+r.status+'）'); }
    if(!r.ok) throw new Error(data.error || data.message || ('HTTP '+r.status));
    return data;
  }catch(e){ toast('请求失败：'+e.message); return {error:e.message}; }
}
function toast(msg){ const t=$('toast'); t.textContent=msg; t.classList.add('show'); clearTimeout(t._t); t._t=setTimeout(()=>t.classList.remove('show'),2400); }
function post(path,data){ return api(path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data||{})}); }

function renderNav(){
  $('nav').innerHTML = PAGES.map(([k,t,ic])=>`<button class="${k===current?'active':''}" onclick="go(${js(k)})"><span class="ic">${esc(ic)}</span><span>${esc(t)}</span></button>`).join('');
  const p = PAGES.find(x=>x[0]===current);
  $('title').textContent = p[1]; $('subtitle').textContent = p[3];
  // 右侧悬浮操作条：作业页/课程页显示，其它页隐藏；按页面切换主按钮文案。
  const fab=$('hwFab'), fm=$('fabMain');
  const show=(current==='homework'||current==='courses');
  if(fab) fab.classList.toggle('show', show);
  if(fm){
    if(current==='homework'){ fm.innerHTML='📤 提交作业 <span class="fab-badge" id="hwFabCount" style="display:none">0</span>'; fm.title='提交勾选的作业'; }
    else if(current==='courses'){ fm.innerHTML='▶ 批量刷课 <span class="fab-badge" id="hwFabCount" style="display:none">0</span>'; fm.title='批量刷勾选的课程'; }
  }
  updateFabCount();
}
// 悬浮主按钮按当前页分派动作。
function fabPrimary(){ if(current==='courses') queueBrushBatch(); else doHomework(); }
// 更新悬浮按钮上的勾选数徽标（作业 .hck / 课程 .cchk）。
function updateFabCount(){
  const sel=current==='courses'?'.cchk:checked':'.hck:checked';
  const n=document.querySelectorAll(sel).length;
  const b=$('hwFabCount'); if(!b) return;
  b.textContent=n; b.style.display=n>0?'grid':'none';
}
function go(k){ if(window._taskTimer){clearInterval(window._taskTimer);window._taskTimer=null;} current=k; renderNav(); refresh(); }

function refresh(){ renderNav(); loadAccounts().then(()=>renderTop()); const fn={dashboard:pageDashboard,platforms:pagePlatforms,courses:pageCourses,homework:pageHomework,tasks:pageTasks,proxies:pageProxies,schedules:pageSchedules,activity:pageActivity,settings:pageSettings,manual:pageManual,bankcache:pageBankCache,logs:pageLogs}[current]; fn&&fn(); api('/api/health').then(h=>{
  const el=$('health'); const ok=h&&h.ok; el.className='pill '+(ok?'ok':'err'); el.innerHTML=`<span class="dot"></span>${ok?'服务在线':'离线'}`;
}); }
function renderTop(){ const bar=document.querySelector('.top-actions'); if(!bar) return;
  let sel=bar.querySelector('#accSel');
  const opts=accountOptions(true);
  if(!sel){ sel=document.createElement('select'); sel.id='accSel'; sel.className='btn sm'; sel.onchange=e=>setAccount(e.target.value); bar.insertBefore(sel,bar.firstChild); }
  sel.innerHTML=opts; sel.value=selectedAccount;
}

/* ---------- 总览 ---------- */
async function pageDashboard(){
  await loadAccounts(); // 先加载账号，否则下拉只剩"全部账号"
  $('content').innerHTML=`<div class="dash-acc-wrap"><b>当前账号</b>
      <select id="dashAcc" class="global-acc" onchange="setAccount(this.value)">${accountOptions(true)}</select></div>
    <div class="grid g4" id="metrics"></div><div class="section" id="dash2"></div>`;
  const da=$('dashAcc'); if(da) da.value=selectedAccount;
  const [tq,ac,bank,manual]=await Promise.all([
    api('/api/tasks'),api('/api/accounts'),
    api('/api/bank-cache').catch(()=>({count:0})),
    api('/api/manual-answers').catch(()=>({answers:{}})),
  ]);
  const accounts=ac.items||[];
  const loggedCount=accounts.filter(a=>a.zhs||a.icve||a.chaoxing).length;
  const manualCount=Object.keys(manual.answers||{}).length;
  $('metrics').innerHTML=[
    ['已登录账号', loggedCount+'/'+accounts.length, '共 '+accounts.length+' 个档案'],
    ['队列任务', tq.stats?.running??0, '运行中 / 共 '+(tq.stats?.total??0)],
    ['题库缓存', bank.count??0, '已缓存题目答案'],
    ['手动题库', manualCount, '预置答案条目'],
  ].map(([l,v,f])=>`<div class="card metric"><div class="label">${l}</div><div class="val">${esc(v)}</div><div class="foot">${esc(f)}</div></div>`).join('');
  $('dash2').innerHTML=`<div class="card" id="progCard"></div><div class="card"><h3>快速开始</h3><div class="desc">常用操作一步到位</div>
    <div class="row wrap" style="gap:8px"><button class="btn primary" onclick="go('platforms')">平台登录</button><button class="btn" onclick="go('courses')">课程</button><button class="btn" onclick="go('homework')">作业</button><button class="btn" onclick="go('tasks')">队列</button><button class="btn" onclick="go('settings')">设置</button><button class="btn" onclick="go('manual')">手动题库</button></div></div>`;
  renderProgCard(tq.items||[]);
  if(window._progTimer)clearInterval(window._progTimer);
  window._progTimer=setInterval(()=>{if(current==='dashboard')api('/api/tasks').then(d=>renderProgCard(d.items||[]));},2000);
}
function renderProgCard(items){
  const el=$('progCard'); if(!el)return;
  // 显示所有活跃任务（running/queued），多账号并行时每个账号各自一块进度。
  // 关键：按 created/id 稳定排序 + 复用 DOM 节点，避免 sync.Map 乱序和整块重建导致卡片跳来跳去。
  // 只显示仍在运行/排队的任务；已结束（done/failed/cancelled）的一律不显示。
  const shown=(items||[]).filter(x=>x.status==='running'||x.status==='queued');
  shown.sort((a,b)=>(a.created||0)-(b.created||0) || String(a.id||'').localeCompare(String(b.id||'')));
  if(!shown.length){
    if(el.dataset.state!=='empty'){ el.innerHTML='<h3>进度总览</h3><div class="empty">开始刷课或做作业后，这里实时显示进度与答题预览。</div>'; el.dataset.state='empty'; }
    return;
  }
  if(el.dataset.state!=='list'){
    el.innerHTML='<h3 style="margin:0 0 8px">进度总览</h3><div id="progList"></div>'; el.dataset.state='list';
  }
  const list=$('progList'); if(!list) return;
  const ids=shown.map(t=>String(t.id||''));
  [...list.children].forEach(ch=>{ if(!ids.includes(ch.dataset.tid)) ch.remove(); });
  shown.forEach((t,i)=>{
    const tid=String(t.id||'');
    let card=list.querySelector('[data-tid="'+CSS.escape(tid)+'"]');
    if(!card){ card=document.createElement('div'); card.dataset.tid=tid; list.appendChild(card); }
    card.innerHTML=renderProgCardOne(t,shown.length>1);
    if(list.children[i]!==card) list.insertBefore(card,list.children[i]||null);
  });
}
function renderProgCardOne(t,multi){
  const vs=(t.videos||[]).filter(v=>v.pct<100&&Date.now()-(v.ts||0)<20000);
  const wp=t.workPreview;
  const hasWp=wp&&((wp.questions&&wp.questions.length)||wp.title||wp.phase);
  // 刷课场景：用视频自身进度作为主进度条，避免单线程压缩后的百分比看起来像 0%。
  const mainPct=vs.length?Math.round(vs.reduce((a,v)=>a+(v.pct||0),0)/vs.length):(t.progress||0);
  let h=`<div class="row spread"><b>${multi?`👤 ${esc(t.account||'当前账号')} · `:''}${esc(t.name||'')}</b><span class="tag hi">${esc(t.status)}</span></div><div class="small muted" style="margin-top:6px">${esc(t.message||'')}</div>
    <div class="bar" style="margin:8px 0"><i style="width:${mainPct}%"></i></div><div class="small muted">${mainPct}%</div>`;
  if(vs.length) h+=`<div style="margin-top:10px"><div class="small muted">并发视频（${vs.length} 路）</div>${vs.map(v=>`<div style="margin:6px 0"><div class="small muted">${esc(v.name)} ${Math.round(v.pct||0)}% · ${v.played||0}s/${v.duration||0}s</div><div class="bar"><i style="width:${v.pct||0}%"></i></div></div>`).join('')}</div>`;
  if(hasWp){ const qs=(wp.questions||[]).slice(0,8); h+=`<div style="margin-top:10px;border-top:1px solid var(--stroke);padding-top:8px"><div class="small muted">答题预览：${esc(wp.title||'')} · ${esc(wp.phase||'')} (${wp.total||0}题)</div>${qs.map(q=>`<div style="margin:5px 0;padding:5px;background:var(--surface);border-radius:6px"><div class="small">${esc(q.title||'')}</div><div class="small muted">→ ${esc(q.answer||'待答')}</div></div>`).join('')}</div>`; }
  return multi?`<div class="card" style="margin:8px 0;padding:10px;border:1px solid var(--stroke);border-radius:8px">${h}</div>`:h;
}

/* ---------- 平台登录（所有账号卡片） ---------- */
let PLAT_STATUS=[];  // 验证结果缓存：每项 {slug,name,zhs,icve,chaoxing}
let CX_NICKNAMES={}; // slug -> 学习通账号昵称
let ZHS_NICKNAMES={}; // slug -> 智慧树账号昵称（CASLOGC.realName）
async function loadNicknames(){
  for(const a of ACCOUNTS){
    try{ const d=await api('/api/login/nickname?slug='+encodeURIComponent(a.slug));
      CX_NICKNAMES[a.slug]=d.nickname||'';
      ZHS_NICKNAMES[a.slug]=d.zhs_nickname||''; }catch(e){}
  }
}
const STATE_LABEL={VALID:'有效',EXPIRED:'已失效',NONE:'未登录',ERROR:'错误'};
// 统一登录态判定：验证接口返回 VALID/EXPIRED/NONE 字符串；账号列表返回 bool（文件存在）。
// 任何不在白名单里的值（含 true、"true"、undefined）都不应被当成 VALID。
function normState(v){
  if(v==='VALID'||v==='EXPIRED'||v==='NONE'||v==='ERROR') return v;
  if(v===true||v===1||v==='1'||v==='true') return 'FILE';
  return 'NONE';
}
// 卡片徽标：真实三态字符串（VALID/EXPIRED/NONE/ERROR）永远优先，与 Java 版一致。
// /api/accounts 经登录态扫描器叠加后本身就是三态字符串，不能再按 bool 误判为"未登录"。
function stateBadge(v, verified){
  const st=normState(v);
  if(st==='VALID') return '<span class="tag ok">有效</span>';
  if(st==='EXPIRED') return '<span class="tag err">已失效</span>';
  if(st==='ERROR') return '<span class="tag err">错误</span>';
  if(st==='NONE') return '<span class="tag warn">未登录</span>';
  // 仅当值就是文件态 bool（旧数据、无三态）时才走这里。
  if(st==='FILE') return '<span class="tag ok">已登录</span>';
  return '<span class="tag warn">未登录</span>';
}
async function pagePlatforms(){
  if(!document.getElementById('loginModal')){
    const d=document.createElement('div'); d.id='loginModal';
    d.style.cssText='display:none;position:fixed;inset:0;background:rgba(0,0,0,.5);z-index:100;place-items:center';
    d.innerHTML='<div class="card" style="width:440px"><h3 id="lmTitle">登录</h3><div id="lmBody"></div><div class="row" style="justify-content:flex-end;margin-top:12px"><button class="btn" onclick="closeLogin()">关闭</button></div></div>';
    document.body.appendChild(d);
  }
  $('content').innerHTML=`<div class="card" style="margin-bottom:16px"><div class="row wrap" style="gap:10px">
    <h3 style="margin:0">平台登录</h3><span class="spacer"></span>
    <button class="btn sm" id="verifyBtn" onclick="verifyAllAccounts()">验证所有账号状态</button>
    <button class="btn sm" onclick="newAccountPrompt()">+ 新建账号</button>
    </div>
    <div class="desc" style="margin-top:6px">每个账号独立保存三个平台的登录态。卡片显示状态，点平台「登录」进行扫码或导入。</div></div>
    <div id="platCards" class="grid g2"></div>`;
  await loadAccounts();
  loadNicknames().then(()=>renderPlatCards());
  renderPlatCards();
}
async function renderPlatCards(){
  // 有验证缓存时：每个账号用自己那一行做三态判定；没验证过才回退到 /api/accounts 的 bool。
  const statusMap={};
  if(PLAT_STATUS.length) for(const r of PLAT_STATUS) statusMap[r.slug]=r;
  const cards=ACCOUNTS.map(a=>{
    const st=statusMap[a.slug];
    const verified=!!st;
    const source=verified?st:a;
    const row=(key,n)=>{
      const name=(key==='chaoxing'?CX_NICKNAMES[a.slug]:key==='zhs'?ZHS_NICKNAMES[a.slug]:'')||'';
      const nick=name?` <span class="small muted">(${esc(name)})</span>`:'';
      return `<div class="row spread" style="padding:8px 0;border-bottom:1px solid var(--stroke)">
      <span>${n}${nick}</span><div class="row" style="gap:8px">${stateBadge(source[key],verified)}
      <button class="btn sm" onclick="openLogin(${js(key)},${js(n)},${js(a.slug)})">登录</button></div></div>`;
    };
    return `<div class="card"><div class="row spread">
      <div><h3 style="margin:0;display:inline">${esc(a.name)}</h3>
        <span class="small muted"> ${esc(a.slug)}</span></div>
      <div class="row" style="gap:6px">
        ${a.current?'<span class="tag hi">当前</span>':`<button class="btn sm" onclick="switchAccount(${js(a.slug)})">切换</button>`}
        <button class="btn sm" onclick="refreshAccount(${js(a.slug)})" title="刷新该账号三平台状态">刷新</button>
        <button class="btn sm" onclick="renameAccount(${js(a.slug)},${js(a.name)})" title="重命名账号（登录态不受影响）">改名</button>
        <button class="btn sm danger" onclick="deleteAccount(${js(a.slug)})" title="删除账号">删</button>
      </div></div>
      ${row('zhs','智慧树')}${row('icve','智慧职教')}${row('chaoxing','学习通')}</div>`;
  }).join('');
  $('platCards').innerHTML=cards||'<div class="card"><div class="empty">暂无账号，请先到「管理账号」新建</div></div>';
}
async function refreshAccount(slug){
  // 只探测该账号：接口按 account 过滤，避免把其他账号的缓存一并覆盖。
  const d=await api('/api/accounts/verify?account='+encodeURIComponent(slug));
  const items=d.items||[];
  PLAT_STATUS=PLAT_STATUS.filter(r=>r.slug!==slug).concat(items);
  await loadAccounts();
  renderPlatCards();
  toast('已刷新 '+slug+' 的状态');
}
async function switchAccount(slug){
  await post('/api/accounts/switch',{slug});
  selectedAccount=slug; localStorage.setItem('ch-account',slug);
  toast('已切换到 '+slug); refresh();
}
async function deleteAccount(slug){
  if(!confirm('删除账号 '+slug+'？它的登录态和配置会一起删除。')) return;
  await post('/api/accounts/delete',{slug});
  selectedAccount=''; localStorage.removeItem('ch-account');
  toast('已删除'); refresh();
}
async function renameAccount(slug, oldName){
  const name=prompt('给账号「'+(oldName||slug)+'」起个新名字（只改显示名，登录态不变）：', oldName||slug);
  if(!name||!name.trim()||name.trim()===oldName) return;
  const d=await post('/api/accounts/rename',{slug,name:name.trim()});
  if(d.ok){ toast('已改名为：'+name.trim()); await loadAccounts(); renderPlatCards(); refresh(); }
  else toast('改名失败：'+(d.error||''));
}
async function newAccountPrompt(){
  const name=prompt('新档案名称');
  if(!name||!name.trim()) return;
  const d=await post('/api/accounts/create',{name:name.trim()});
  toast(d.slug?'已创建：'+d.slug:'创建失败'); refresh();
}
async function verifyAllAccounts(){
  const btn=$('verifyBtn'); if(btn){btn.disabled=true;btn.textContent='验证中…';}
  const d=await api('/api/accounts/verify');
  PLAT_STATUS=d.items||[];
  if(btn){btn.disabled=false;btn.textContent='验证所有账号状态';}
  await loadAccounts();
  if(current==='platforms') renderPlatCards();
  toast('验证完成');
}
function closeLogin(){ const m=$('loginModal'); if(m) m.style.display='none'; if(window._qrTimer){clearInterval(window._qrTimer);window._qrTimer=null;} }
function openLogin(plat,name,slugArg){
  const m=$('loginModal'); m.style.display='grid';
  $('lmTitle').textContent='登录 '+name;
  const slug=slugArg||selectedAccount||'default';
  let body='';
  if(plat==='zhs'||plat==='icve'){
    if(plat==='icve') body=`<p class="small muted">智慧职教需从浏览器 F12 控制台执行 <code>localStorage.getItem('token')</code> 取得 token，粘贴到下方。</p>
      <textarea id="icveTok" placeholder="粘贴 sso token"></textarea>
      <button class="btn primary" style="margin-top:10px" onclick="doIcveToken()">保存 token</button>`;
    else body=`<p class="small muted">用智慧树 APP 扫一扫下方二维码</p><div style="text-align:center"><img id="lmQr" style="width:220px;height:220px"></div><p id="lmMsg" class="small muted">正在生成二维码…</p>`;
  } else {
    // 学习通：两种登录 tab
    body=`<div class="row" style="gap:8px;margin-bottom:10px"><button class="btn sm primary" id="tabQr" onclick="cxTab('qr')">二维码</button><button class="btn sm" id="tabPwd" onclick="cxTab('pwd')">账号密码</button></div>
      <div id="cxQrBox"><p class="small muted">用学习通 APP 扫一扫下方二维码</p><div style="text-align:center"><img id="lmQr" style="width:220px;height:220px"></div><p id="lmMsg" class="small muted">正在生成二维码…</p></div>
      <div id="cxPwdBox" style="display:none"><input id="cxUser" placeholder="账号" style="width:100%;margin-bottom:8px"><input id="cxPass" type="password" placeholder="密码" style="width:100%;margin-bottom:8px"><button class="btn primary" onclick="doCxPwd()">登录</button></div>`;
  }
  $('lmBody').innerHTML=body;
  window._loginPlat=plat; window._loginSlug=slug;
  if(plat==='zhs') startQr('zhs');
  else if(plat==='chaoxing') startQr('chaoxing');
}
function cxTab(t){
  $('cxQrBox').style.display=t==='qr'?'':'none'; $('cxPwdBox').style.display=t==='pwd'?'':'none';
  $('tabQr').className='btn sm '+(t==='qr'?'primary':''); $('tabPwd').className='btn sm '+(t==='pwd'?'primary':'');
  if(t==='qr'){ const img=$('lmQr'); if(img && !img.src) startQr('chaoxing'); }
}
// 二维码失效时显示「重新生成」按钮（点击后重新走 /api/qrlogin/start）。
function showQrRetry(plat, msg){
  const m=$('lmMsg'); if(!m) return;
  m.innerHTML=esc(msg||'二维码已失效')+' '+qrRefreshBtn(plat);
  const img=$('lmQr'); if(img){ img.src=''; img.style.opacity='.35'; }
}
// 常驻「刷新二维码」按钮：二维码等待期间也可随时重新生成。
function qrRefreshBtn(plat){
  return '<button class="btn sm" style="margin-left:8px" onclick="refreshQr()">刷新二维码</button>';
}
function refreshQr(){ startQr(window._loginPlat||'zhs'); }
function setQrMsg(plat,msg){
  const m=$('lmMsg'); if(!m) return;
  m.innerHTML=esc(msg||'')+' '+qrRefreshBtn(plat);
}
async function startQr(plat){
  const d=await post('/api/qrlogin/start',{slug:window._loginSlug,platform:plat});
  if(!d.id){ showQrRetry(plat,'二维码生成失败'); return; }
  if(d.qr){ const img=$('lmQr'); if(img){ img.src='data:image/png;base64,'+d.qr; img.style.opacity='1'; } }
  window._loginPlat=plat;
  setQrMsg(plat,'扫码后请在手机确认（二维码过期可点右侧刷新）');
  if(window._qrTimer) clearInterval(window._qrTimer);
  window._qrTimer=setInterval(async()=>{
    const st=await api('/api/login/poll?platform='+plat+'&id='+d.id);
    if(st.qr){ const img=$('lmQr'); if(img && (!img.src||img.style.opacity==='.35')){ img.src='data:image/png;base64,'+st.qr; img.style.opacity='1'; } }
    if(st.state==='success'){ clearInterval(window._qrTimer); toast('登录成功'); setTimeout(async()=>{
        closeLogin();
        // 后端已作废旧的三态缓存；这里立刻重新验证登录账号，避免刷新后仍显示旧状态。
        const slug=window._loginSlug;
        try{ const v=await api('/api/accounts/verify?account='+encodeURIComponent(slug));
          const items=v.items||[];
          PLAT_STATUS=PLAT_STATUS.filter(r=>r.slug!==slug).concat(items); }catch(e){ PLAT_STATUS=[]; }
        await loadNicknames();
        refresh();
      },600); }
    else if(st.state==='need2fa'){ clearInterval(window._qrTimer); toast('需要双因子二次校验'); if(st.twoFactorUrl) window.open(st.twoFactorUrl,'_blank'); }
    else if(st.state==='failed'||st.state==='expired'){
      clearInterval(window._qrTimer);
      showQrRetry(plat, st.message||'二维码已过期');
    } else {
      setQrMsg(plat, st.message||st.state);
    }
  },1200);
}
function startCxQr(){ startQr('chaoxing'); }
async function doCxPwd(){
  const d=await post('/api/login/password',{slug:window._loginSlug,username:$('cxUser').value,password:$('cxPass').value});
  toast(d.message||'');
  if(d.ok){
    const slug=window._loginSlug; closeLogin();
    try{ const v=await api('/api/accounts/verify?account='+encodeURIComponent(slug));
      PLAT_STATUS=PLAT_STATUS.filter(r=>r.slug!==slug).concat(v.items||[]); }catch(e){ PLAT_STATUS=[]; }
    await loadNicknames(); refresh();
  }
}
async function doIcveToken(){
  const d=await post('/api/login/icve/token',{slug:window._loginSlug,token:$('icveTok').value});
  toast(d.ok?'已保存':'失败：'+d.message);
  if(d.ok){
    const slug=window._loginSlug; closeLogin();
    try{ const v=await api('/api/accounts/verify?account='+encodeURIComponent(slug));
      PLAT_STATUS=PLAT_STATUS.filter(r=>r.slug!==slug).concat(v.items||[]); }catch(e){ PLAT_STATUS=[]; }
    refresh();
  }
}

/* ---------- 课程 ---------- */
async function pageCourses(){
  $('content').innerHTML=accountPicker('courses','renderCourseBody')+'<div id="cBody"></div>';
  renderCourseBody();
}
function renderCourseBody(){
  const plat=getFilter('cPlat','all'), deep=getFilter('cDeep','0'), undone=getFilter('cUndone','0');
  $('cBody').innerHTML=`<div class="card"><div class="toolbar">
    <select id="cPlat" onchange="saveFilter('cPlat',this.value)"><option value="all">全部课程</option>${PLATS.map(([v,n])=>`<option value="${v}" ${v===plat?'selected':''}>${n}</option>`).join('')}</select>
    <label class="small muted"><input type="checkbox" id="cDeep" ${deep==='1'?'checked':''} onchange="saveFilter('cDeep',this.checked?'1':'0')"> 含章节进度</label>
    <label class="small muted"><input type="checkbox" id="cUndone" ${undone==='1'?'checked':''} onchange="saveFilter('cUndone',this.checked?'1':'0');renderCoursesLocal()"> 只看未完成</label>
    <button class="btn primary" id="cRescanBtn" onclick="loadCourses(false)" title="重新扫描并保存到服务端">重新扫描</button>
    <button class="btn" id="cLoadBtn" onclick="loadCourses(true)">读缓存</button>
    <span class="spacer"></span><span class="small muted" id="cCount"></span>
  </div><div id="cList"><div class="empty">正在读取缓存…</div></div></div>`;
  // 进入页面先读服务端缓存（秒回），不触发重新扫描
  loadCourses(true);
}
let COURSE_ROWS=[];
async function loadCourses(cached){
  const btn=cached?$('cLoadBtn'):$('cRescanBtn');
  if(btn){btn.disabled=true;btn.textContent=cached?'读取中…':'扫描中…';}
  const plat=$('cPlat').value, deep=$('cDeep').checked?1:0;
  $('cList').innerHTML=`<div class="empty">${cached?'读取缓存中…':'正在重新扫描课程（可能较慢）…'}</div>`;
  const acc=pageAcc('courses');
  let url=`/api/courses?platform=${plat}&deep=${deep}`+(cached?'&cached=1':'');
  if(acc) url+=`&account=${encodeURIComponent(acc)}`;
  const d=await api(url);
  if(btn){btn.disabled=false;btn.textContent=cached?'读缓存':'重新扫描';}
  if(d.error){ $('cList').innerHTML=`<div class="empty">加载失败：${esc(d.message||d.error)}</div>`; return; }
  COURSE_ROWS=d.courses||[];
  renderCoursesLocal();
}
function brushable(r){ return r.total>0 && r.done<r.total; }
function renderCoursesLocal(){
  const undone=$('cUndone').checked;
  // 「只看未完成」只显示确有未完成任务点的课（total>0 且 done<total）；
  // 无视频任务(total=0)/已全部完成(done>=total)都不算未完成。
  const rows=undone ? COURSE_ROWS.filter(brushable) : COURSE_ROWS;
  $('cCount').textContent=`共 ${rows.length} / ${COURSE_ROWS.length} 门`;
  const batchBtn=`<button class="btn primary" style="margin-bottom:12px" onclick="queueBrushBatch()">批量刷课（勾选的课程）</button>`;
  if(!rows.length){ $('cList').innerHTML='<div class="empty">没有课程</div>'+batchBtn; return; }
  const allAccounts=pageAcc('courses')==='';
  // 每项带 COURSE_ROWS 索引，全部账号下不同账号同 key 也不串位。
  const indexed=rows.map(r=>({r,idx:COURSE_ROWS.indexOf(r)}));
  const courseRow=it=>{const r=it.r; const can=brushable(r); return `<tr><td>${can?`<input type="checkbox" class="cchk" aria-label="选择课程" value="${it.idx}" onchange="updateFabCount()">`:''}</td><td>${esc(r.name)}</td><td><span class="tag">${esc(r.platform_name||platLabel(r.platform))}</span></td>
    <td><div class="row"><div class="bar" style="flex:1"><i style="width:${Math.round(r.pct||0)}%"></i></div><span class="small muted">${r.done}/${r.total}</span></div></td>
    <td><span class="tag ${r.status&&r.status.includes('已完成')?'ok':''}">${esc(r.status)}</span></td>
    <td>${can?`<button class="btn sm" onclick="queueBrush(${js(r.platform)},${js(r.key)},${js(r.name)},${js(r.account||'')})">刷课</button>`:''}</td></tr>`;};
  const table=items=>`<table><thead><tr><th>${items.some(it=>brushable(it.r))?'<input type="checkbox" aria-label="全选本课程" onchange="this.closest(\'table\').querySelectorAll(\'.cchk\').forEach(c=>c.checked=this.checked);updateFabCount()">':''}</th><th>课程</th><th>平台</th><th style="width:180px">进度</th><th>状态</th><th></th></tr></thead><tbody>${items.map(courseRow).join('')}</tbody></table>`;
  let body;
  if(allAccounts){
    // 全部账号：按账号分组，每组一个折叠块。
    const groups=Object.create(null);
    indexed.forEach(it=>{ const k=it.r.account||'_'; (groups[k]=groups[k]||{name:it.r.accountName||it.r.account||'未命名账号',items:[]}).items.push(it); });
    body=Object.entries(groups).map(([slug,g])=>`
      <div class="card" style="margin-bottom:14px">
        <div class="row spread"><b>👤 ${esc(g.name)}</b><span class="small muted">${g.items.length} 门课</span></div>
        ${table(g.items)}
      </div>`).join('');
  } else {
    body=table(indexed);
  }
  $('cList').innerHTML=batchBtn+body;
  updateFabCount();
}
async function queueBrush(plat,key,name,account){
  // 全部账号视图下每行带自己的 account，优先用它，避免刷错账号。
  const acc=account||pageAcc('courses');
  const d=await post('/api/tasks/submit',{action:'brush',name:'刷课 '+name,platform:plat,keys:[key],account:acc});
  if(d.task_id){ toast('已加入队列：'+d.task_id); go('tasks'); }
  else toast(d.error||'提交失败');
}
// 批量刷课：按 (account, platform) 分组提交，每组一个任务；不同账号/平台并行且互不串号。
async function queueBrushBatch(){
  const idxs=[...document.querySelectorAll('.cchk:checked')].map(c=>Number(c.value));
  if(!idxs.length){ toast('请先勾选课程'); return; }
  const picked=idxs.map(i=>COURSE_ROWS[i]).filter(Boolean).filter(brushable);
  const groups=Object.create(null);
  picked.forEach(r=>{
    const acc=r.account||pageAcc('courses')||'';
    const k=acc+'|'+(r.platform||'');
    (groups[k]=groups[k]||{acc,plat:r.platform||'',rows:[]}).rows.push(r);
  });
  let ok=0; const errs=[];
  for(const g of Object.values(groups)){
    const keys=[...new Set(g.rows.map(r=>r.key))];
    const name='批量刷课 '+keys.length+' 门'+(g.acc?' · '+g.acc:'');
    const d=await post('/api/tasks/submit',{action:'brush',name,platform:g.plat,keys,account:g.acc});
    if(d.task_id) ok++; else errs.push(d.error||'提交失败');
  }
  if(ok){ toast(`已加入队列 ${ok} 个任务`+(errs.length?'；'+errs.length+' 组被拒：'+errs[0]:'')); go('tasks'); }
  else toast(errs[0]||'提交失败');
}

/* ---------- 作业 ---------- */
let HW_ROWS=[];
async function pageHomework(){
  $('content').innerHTML=accountPicker('homework','renderHomeworkBody')+'<div id="hBody"></div>';
  renderHomeworkBody();
}
function renderHomeworkBody(){
  const plat=getFilter('hPlat',''), undone=getFilter('hUndone','1'), course=getFilter('hCourse','');
  $('hBody').innerHTML=`<div class="card"><div class="toolbar">
    <select id="hPlat" onchange="saveFilter('hPlat',this.value)">${platOptions(plat)}</select>
    <select id="hCourse" onchange="saveFilter('hCourse',this.value);renderHomework()"><option value="">全部课程</option></select>
    <label class="small muted"><input type="checkbox" id="hUndone" ${undone==='1'?'checked':''} onchange="saveFilter('hUndone',this.checked?'1':'0');renderHomework()"> 只看未完成</label>
    <button class="btn primary" id="hScanBtn" onclick="loadHomework(false)" title="重新扫描并保存到服务端">重新扫描</button>
    <button class="btn" id="hCacheBtn" onclick="loadHomework(true)">读缓存</button>
    <span class="spacer"></span><span class="small muted" id="hCount"></span>
    <button class="btn primary" onclick="doHomework()" title="提交勾选的作业（也可点右下角悬浮按钮）">📤 提交选中的作业</button>
  </div><div id="hList"><div class="empty">正在读取缓存…</div></div></div>`;
  // 进页面先读缓存，秒回
  loadHomework(true);
}
async function loadHomework(cached){
  const btn=cached?$('hCacheBtn'):$('hScanBtn');
  if(btn){btn.disabled=true;btn.textContent=cached?'读取中…':'扫描中…';}
  $('hList').innerHTML=`<div class="empty">${cached?'读取缓存中…':'正在重新扫描作业（可能较慢）…'}</div>`;
  const acc=pageAcc('homework');
  let url=`/api/homework?platform=${$('hPlat').value}`+(cached?'&cached=1':'');
  if(acc) url+=`&account=${encodeURIComponent(acc)}`;
  const d=await api(url);
  if(btn){btn.disabled=false;btn.textContent=cached?'读缓存':'重新扫描';}
  HW_ROWS=d.items||[];
  // 课程下拉
  const courses=[...new Set(HW_ROWS.map(r=>r.course))];
  const hc=$('hCourse'); const prev=hc.value||getFilter('hCourse','');
  hc.innerHTML='<option value="">全部课程</option>'+courses.map(c=>`<option value="${esc(c)}">${esc(c)}</option>`).join('');
  if(courses.includes(prev)) hc.value=prev; saveFilter('hCourse',hc.value);
  renderHomework();
}
// 可本地作答：智慧树作业 + 学习通课程作业（cxhw:，章节检测 cx: 走刷课流程）。
function isHwSelectable(r){
  if(r.platform==='zhs') return true;
  if(r.platform==='chaoxing') return String(r.key||'').startsWith('cxhw:') || String(r.key||'').startsWith('cx:');
  return false;
}
function renderHomework(){
  let rows=HW_ROWS.filter(r=>!$('hCourse').value || r.course===$('hCourse').value);
  if($('hUndone').checked) rows=rows.filter(r=>!(r.state&&(r.state.includes('已完成')||r.state.includes('已提交'))));
  $('hCount').textContent=`共 ${rows.length} 项 / ${HW_ROWS.length} 项`;
  if(!rows.length){ $('hList').innerHTML='<div class="empty">没有作业</div>'; return; }
  const allAccounts=pageAcc('homework')==='';
  // 分组标题统一带平台前缀（智慧树课程名自带 [知到]，学习通/职教没有，这里补齐保持一致）。
  const groupTitle=(course,items)=>{
    const p=items&&items[0]&&items[0].r?items[0].r.platform:'';
    const tag=p?`<span class="tag" style="margin-right:6px">${esc(platLabel(p))}</span>`:'';
    const clean=String(course||'').replace(/^\[知到\]\s*/,'').replace(/^\[学习通\]\s*/,'').replace(/^\[智慧职教\]\s*/,'');
    return tag+esc(clean);
  };
  const hwTable=items=>`<table><thead><tr><th>${items.some(it=>isHwSelectable(it.r))?'<input type="checkbox" aria-label="全选" onchange="this.closest(\'table\').querySelectorAll(\'.hck\').forEach(c=>c.checked=this.checked);updateFabCount()">':''}</th><th>作业</th><th>平台</th><th>状态</th></tr></thead><tbody>
    ${items.map(it=>{const r=it.r; return `<tr><td>${isHwSelectable(r)?`<input type="checkbox" class="hck" aria-label="选择作业" value="${it.idx}" onchange="updateFabCount()">`:''}</td><td>${esc(r.name)}${r.platform==='chaoxing'&&!isHwSelectable(r)?' <a href="https://i.chaoxing.com/" target="_blank" rel="noopener noreferrer">前往学习通手动作答</a>':r.platform==='icve'?' <span class="small muted">仅查看</span>':''}</td><td><span class="tag">${esc(r.platform_name||platLabel(r.platform))}</span></td><td><span class="tag ${r.state&&r.state.includes('未')?'warn':'ok'}">${esc(r.state)}</span></td></tr>`;}).join('')}
  </tbody></table>`;
  // 每项带 HW_ROWS 中的索引，避免全部账号下不同账号同 key 串位。
  const indexed=rows.map(r=>({r,idx:HW_ROWS.indexOf(r)}));
  let body;
  if(allAccounts){
    const byAcc=Object.create(null);
    indexed.forEach(it=>{const k=it.r.account||'_';(byAcc[k]=byAcc[k]||{name:it.r.accountName||it.r.account||'未命名账号',courses:Object.create(null)});(byAcc[k].courses[it.r.course]=byAcc[k].courses[it.r.course]||[]).push(it);});
    body=Object.entries(byAcc).map(([slug,g])=>`<div class="card" style="margin-bottom:14px"><div class="row spread"><b>👤 ${esc(g.name)}</b><span class="small muted">${indexed.filter(it=>(it.r.account||'_')===slug).length} 项</span></div>
      ${Object.entries(g.courses).map(([course,items])=>`<div style="margin:12px 0"><div class="row spread" style="padding:6px 0;border-bottom:1px solid var(--stroke)"><b>${groupTitle(course,items)}</b><span class="small muted">${items.length} 项</span></div>${hwTable(items)}</div>`).join('')}</div>`).join('');
  } else {
    const groups=Object.create(null);
    indexed.forEach(it=>{(groups[it.r.course]=groups[it.r.course]||[]).push(it);});
    body=Object.entries(groups).map(([course,items])=>`<div style="margin-bottom:18px"><div class="row spread" style="padding:8px 0;border-bottom:2px solid var(--stroke)"><b>${groupTitle(course,items)}</b><span class="small muted">${items.length} 项作业</span></div>${hwTable(items)}</div>`).join('');
  }
  $('hList').innerHTML=body+(indexed.some(it=>isHwSelectable(it.r))?'<div style="margin-top:14px"><button class="btn primary" onclick="doHomework()">提交选中的作业</button></div>':'');
  updateFabCount();
}
async function doHomework(){
  const idxs=[...document.querySelectorAll('.hck:checked')].map(c=>Number(c.value));
  if(!idxs.length){ toast('请先勾选作业'); return; }
  const picked=idxs.map(i=>HW_ROWS[i]).filter(Boolean);
  // 全部账号视图：DoHomeworkFn 按单账号执行，按 account 分组提交成多个任务，避免串账号。
  const byAcc=Object.create(null);
  picked.forEach(r=>{const a=r.account||pageAcc('homework')||'';(byAcc[a]=byAcc[a]||[]).push(r);});
  let ok=0;
  for(const [acc,items] of Object.entries(byAcc)){
    const keys=items.map(r=>r.key);
    const payload=items.map(r=>({key:r.key,name:r.name,state:r.state,course:r.course,platform:r.platform||'',extra:r.extra||{}}));
    const d=await post('/api/tasks/submit',{action:'doHomework',name:'做作业 '+keys.length+' 项'+(acc?' · '+acc:''),keys,items:payload,account:acc});
    if(d.task_id) ok++;
  }
  toast(ok?`已加入队列 ${ok} 个任务`:'提交失败'); go('tasks');
}

/* ---------- 队列池 ---------- */
async function pageTasks(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3>任务队列</h3><span class="spacer"></span><span class="small muted" id="tStats"></span><button class="btn sm" onclick="renderTasks()">↻</button></div><div id="tList"></div></div>`;
  renderTasks();
  if(window._taskTimer) clearInterval(window._taskTimer);
  window._taskTimer=setInterval(()=>{ if(current==='tasks') renderTasks(); },1500);
}
async function renderTasks(){
  const d=await api('/api/tasks'); const rows=d.items||[]; const s=d.stats||{};
  if(!$('tStats')) return;
  $('tStats').textContent=`并发 ${d.concurrency} · 运行 ${s.running} · 排队 ${s.queued} · 完成 ${s.done} · 失败 ${s.failed}`;
  if(!rows.length){ if($('tList').dataset.empty!=='1'){ $('tList').innerHTML='<div class="empty">暂无任务，去课程或作业页提交</div>'; $('tList').dataset.empty='1'; } return; }
  // 时间倒序（新任务在上面）+ 按 id 稳定复用行，避免乱序跳动。
  rows.sort((a,b)=>(b.created||0)-(a.created||0) || String(b.id||'').localeCompare(String(a.id||'')));
  if($('tList').dataset.empty==='1' || !$('tList').querySelector('table')){
    $('tList').innerHTML='<table class="taskTable"><thead><tr><th>任务</th><th>类型</th><th>账号</th><th>进度</th><th>状态 / 详情</th><th>操作</th></tr></thead><tbody></tbody></table>';
    $('tList').dataset.empty='0';
  }
  const tb=$('tList').querySelector('tbody');
  const ids=rows.map(t=>String(t.id||''));
  [...tb.children].forEach(ch=>{ if(!ids.includes(ch.dataset.tid)) ch.remove(); });
  rows.forEach((t,i)=>{
    const tid=String(t.id||'');
    let tr=tb.querySelector('[data-tid="'+CSS.escape(tid)+'"]');
    if(!tr){ tr=document.createElement('tr'); tr.dataset.tid=tid; tb.appendChild(tr); }
    const st=t.status, pct=t.progress||0;
    const stTag=`<span class="tag ${st==='done'?'ok':st==='failed'?'err':st==='running'?'hi':''}">${esc(st)}</span>`;
    tr.innerHTML=`<td class="tt-name" title="${esc(t.name||'')}">${esc(t.name||'')}</td>
     <td><span class="tag">${esc(t.type||t.action||'-')}</span></td>
     <td class="muted tt-acc">${esc(t.account||'当前')}</td>
     <td class="tt-prog"><div class="row"><div class="bar" style="flex:1"><i style="width:${pct}%"></i></div><span class="small muted">${pct}%</span></div></td>
     <td class="tt-detail">${stTag}<div class="small muted tt-msg" title="${esc(t.message||'')}">${esc(t.message||'')}</div></td>
     <td class="tt-act">${['queued','running'].includes(st)?`<button class="btn sm danger" onclick="cancelTask(${js(t.id)})">取消</button>`:''}</td>`;
    if(tb.children[i]!==tr) tb.insertBefore(tr,tb.children[i]||null);
  });
}
async function cancelTask(id){ await post('/api/tasks/cancel',{id}); toast('已取消'); refresh(); }

/* ---------- 日志 ---------- */
async function pageLogs(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3>运行日志</h3><span class="spacer"></span><button class="btn sm" onclick="clearLogs()">清空</button><button class="btn sm" onclick="refresh()">↻</button></div><div class="logbox" id="logBox"></div></div>`;
  const d=await api('/api/logs'); const rows=d.logs||[];
  $('logBox').innerHTML=rows.length?rows.map(l=>`<div class="logline"><span class="t">${new Date(l.time).toLocaleTimeString()}</span><span class="lv lv-${esc(l.level)}">${esc(l.level.toUpperCase())}</span><span>${esc(l.message)}</span></div>`).join(''):'<div class="empty">暂无日志</div>';
}
async function clearLogs(){ await post('/api/logs/clear',{}); refresh(); }

/* ---------- 代理池（对齐 Java） ---------- */
async function pageProxies(){
  $('content').innerHTML=`<div class="grid g2">
    <div class="card"><h3>添加代理</h3><div class="desc">每行一个 host:port，支持批量</div>
      <textarea id="pxText" placeholder="127.0.0.1:8080&#10;1.2.3.4:3128" style="width:100%;min-height:120px"></textarea>
      <div class="row wrap" style="gap:8px;margin-top:10px"><button class="btn primary" onclick="addProxies()">添加</button><button class="btn" onclick="checkProxies()">健康检查</button></div>
      <div class="row" style="gap:8px;margin-top:12px"><span class="small muted">策略</span><select id="pxStrategy" onchange="setPxStrategy()"><option value="round-robin">轮询</option><option value="random">随机</option><option value="least-used">最少使用</option></select></div></div>
    <div class="card"><h3>节点列表</h3><div class="small muted" id="pxStats"></div><div id="pxList" style="margin-top:10px"></div></div></div>`;
  const d=await api('/api/proxies');
  const st=d.stats||{}; const ps=$('pxStats'); if(ps) ps.textContent=`共 ${st.total||0} 个，可用 ${st.alive||0} 个`;
  const sel=$('pxStrategy'); if(sel) sel.value=st.strategy||'round-robin';
  renderProxies(d.items||[]);
}
function renderProxies(items){
  const el=$('pxList'); if(!el) return;
  el.innerHTML=items.length?`<table><thead><tr><th>地址</th><th>状态</th><th>延迟</th><th>用量</th><th></th></tr></thead><tbody>`+
    items.map(p=>`<tr><td>${esc(p.address)}</td><td><span class="tag ${p.alive?'ok':'err'}">${p.alive?'可用':'失效'}</span></td><td>${p.latency_ms>=0?esc(p.latency_ms)+'ms':'—'}</td><td>${esc(p.use_count||0)}</td><td><button class="btn sm danger" onclick="removeProxy(${js(p.address)})">删</button></td></tr>`).join('')+
    '</tbody></table>':'<div class="empty">暂无代理节点</div>';
}
async function addProxies(){ const text=$('pxText').value; const d=await post('/api/proxies/import',{text}); toast('新增 '+(d.added||0)+' 个'); refresh(); }
async function checkProxies(){ toast('检查中…'); const d=await post('/api/proxies/check',{timeout_ms:2000}); renderProxies(d.items||[]); toast('检查完成'); }
async function removeProxy(addr){ await post('/api/proxies/remove',{address:addr}); refresh(); }
async function setPxStrategy(){ const v=$('pxStrategy').value; await post('/api/proxies/strategy',{strategy:v}); toast('策略已更新'); }

/* ---------- 计划任务（对齐 Java） ---------- */
async function pageSchedules(){
  $('content').innerHTML=`<div class="grid g2">
    <div class="card"><h3>新建计划</h3>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">名称</span><input id="sName" style="flex:1" placeholder="每天早九刷课"></div>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">类型</span><select id="sType" onchange="schedTypeChange()"><option value="daily">每天</option><option value="weekly">每周</option><option value="interval">间隔</option></select></div>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">表达式</span><input id="sExpr" placeholder="09:00" style="flex:1"></div>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">动作</span><select id="sAction"><option value="brush">刷课</option><option value="doHomework">做作业</option></select></div>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">平台</span><select id="sPlat" onchange="loadSchedCourses()">${platOptions()}</select></div>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">账号</span><select id="sAcc" onchange="loadSchedCourses()">${accountOptions(true)}</select></div>
      <div class="row" style="gap:8px;margin:8px 0"><span style="min-width:60px">课程</span><select id="sCourse" style="flex:1"><option value="">全部课程</option></select></div>
      <button class="btn primary" style="margin-top:10px" onclick="createSchedule()">添加计划</button></div>
    <div class="card"><h3>计划列表</h3><div id="sList" style="margin-top:10px"></div></div></div>`;
  loadSchedCourses();
  const d=await api('/api/schedules'); renderSchedules(d.items||[]);
}
function schedTypeChange(){ const t=$('sType').value, e=$('sExpr'); if(e) e.placeholder=t==='daily'?'09:00':t==='weekly'?'MON@09:00':'60'; }
async function loadSchedCourses(){
  const plat=$('sPlat').value, acc=$('sAcc').value, sel=$('sCourse'); if(!sel) return;
  let u='/api/courses?platform='+encodeURIComponent(plat||'all')+'&deep=0'; if(acc) u+='&account='+encodeURIComponent(acc);
  const d=await api(u); const courses=d.courses||[];
  sel.innerHTML='<option value="">全部课程</option>'+courses.map(c=>`<option value="${esc(c.key)}">${esc(c.name)}</option>`).join('');
}
function renderSchedules(items){
  const el=$('sList'); if(!el) return;
  el.innerHTML=items.length?items.map(r=>`<div class="row spread" style="padding:8px 0;border-bottom:1px solid var(--stroke)">
    <div><b>${esc(r.name)}</b><div class="small muted">${esc(r.type)} · ${esc(r.expr)} · ${esc(r.action)}</div></div>
    <div class="row" style="gap:6px"><span class="tag ${r.enabled?'ok':'warn'}">${r.enabled?'启用':'停用'}</span>
      <button class="btn sm" onclick="toggleSchedule(${js(r.id)},${!r.enabled})">${r.enabled?'停用':'启用'}</button>
      <button class="btn sm danger" onclick="removeSchedule(${js(r.id)})">删</button></div></div>`).join(''):'<div class="empty">暂无计划</div>';
}
async function createSchedule(){
  const name=$('sName').value, type=$('sType').value, expr=$('sExpr').value, action=$('sAction').value;
  const platform=$('sPlat').value, account=$('sAcc').value, courseKey=$('sCourse').value;
  const courseName=courseKey?($('sCourse').selectedOptions[0]?.text||''):'';
  await post('/api/schedules/create',{name,type,expr,action,payload:{platform,account,courseKey,courseName}});
  toast('计划已添加'); refresh();
}
async function toggleSchedule(id,enabled){ await post('/api/schedules/toggle',{id,enabled}); refresh(); }
async function removeSchedule(id){ await post('/api/schedules/remove',{id}); refresh(); }

/* ---------- 任务动态（对齐 Java） ---------- */
const TAG_META={'task-start':'任务开始','filter':'筛选','course-start':'课程开始','chapter':'章节','course-done':'课程完成','task-end':'任务结束','homework':'作业','login':'登录'};
let ACT_ACC='',ACT_TAG='',ACT_PLAT='';
async function pageActivity(){
  $('content').innerHTML=`<div class="card"><div class="toolbar" style="gap:8px"><h3 style="margin:0">任务动态</h3><span class="spacer"></span>
    <select id="actAcc" onchange="ACT_ACC=this.value;renderActivity()"><option value="">全部账号</option></select>
    <select id="actPlat" onchange="ACT_PLAT=this.value;renderActivity()">${platOptions()}</select>
    <select id="actTag" onchange="ACT_TAG=this.value;renderActivity()"><option value="">全部类型</option></select>
    <button class="btn sm" onclick="renderActivity()">↻</button></div><div id="actList" style="margin-top:12px"></div></div>`;
  const [tags,accs]=await Promise.all([api('/api/logs/activity/tags'),api('/api/accounts')]);
  const ts=$('actTag'); if(ts) ts.innerHTML='<option value="">全部类型</option>'+(tags.tags||[]).map(t=>`<option value="${esc(t)}">${esc(TAG_META[t]||t)}</option>`).join('');
  const as=$('actAcc'); if(as) as.innerHTML='<option value="">全部账号</option>'+(accs.items||[]).map(a=>`<option value="${esc(a.slug)}">${esc(a.name)}</option>`).join('');
  renderActivity();
}
async function renderActivity(){
  let u='/api/logs/activity?limit=300';
  if(ACT_ACC) u+='&account='+encodeURIComponent(ACT_ACC);
  if(ACT_PLAT) u+='&platform='+encodeURIComponent(ACT_PLAT);
  if(ACT_TAG) u+='&tag='+encodeURIComponent(ACT_TAG);
  const d=await api(u); const rows=d.items||[]; const el=$('actList'); if(!el) return;
  el.innerHTML=rows.length?rows.map(r=>`<div class="row spread" style="padding:8px 0;border-bottom:1px solid var(--stroke)">
    <div><span class="tag ${r.level==='ok'?'ok':(r.level==='warn'||r.level==='err')?'err':''}">${esc(TAG_META[r.tag]||r.tag||r.level)}</span> <span>${esc(r.message)}</span></div>
    <span class="small muted">${esc(r.account||'')} ${esc(platLabel(r.platform))} · ${new Date(r.time).toLocaleString()}</span></div>`).join(''):'<div class="empty">暂无动态，刷课/做作业后会记录</div>';
}

/* ---------- 设置（答题来源） ---------- */
// 每项配置的作用说明（key 对应 config.ini 的 key）。
const CFG_DESC={
  zhs_jobs:'知到视频刷课并发课程数。⚠️ 同账号不要>1，多开会触发多窗口(-10)与验证码(-12)，建议保持 1。',
  zhs_speed:'知到视频倍速。协议实测 4x 安全；太高或多线程易风控。',
  zhs_ai_speed:'AI 智课(polymas)专用倍速，不受视频令牌互斥限制，可用更高倍速；不写死，改这里即可。',
  learn_optional:'知到是否学习"可选任务"章节。',
  video_threshold:'AI 视频判定阈值(百分比)，低于该值视为需刷。',
  icve_jobs:'智慧职教并发数。', icve_speed:'智慧职教倍速（锁定 1.0 防风控）。',
  chaoxing_jobs:'学习通并发课程数（章节内任务点另由线程控制）。', chaoxing_speed:'学习通倍速（锁定 1.0；学习通靠多线程提速，不建议倍速）。',
  adaptive:'是否按响应情况自动调整请求速率，降低风控概率。',
  rest_every:'每刷 N 个章节休息一次，0=不休息。', rest_seconds:'每次休息的随机秒数区间，如 15-30。',
  night_off:'夜间暂停刷课。', night_from:'夜间暂停起始小时(0-23)。', night_to:'夜间暂停结束小时(0-23)。',
  max_per_day:'每天最多刷的视频/任务数，0=不限。', device_tag:'设备标识，用于伪装固定客户端。可从预设选择（Chrome/Edge/Safari + 系统），也可自定义。',
  enable:'是否启用作业功能。', threshold:'作业达标分数阈值。', max_submit:'单份作业最大提交次数。', require_all:'要求全部题目都有答案才提交（避免缺答被判错）。',
  enabled:'启用题库/AI/验证码自动通关。', token:'题库 API 密钥（脱敏显示；不改请保持原样，填新值才会覆盖）。',
  url:'题库查询接口地址。', endpoint:'AI 接口地址(OpenAI 兼容，含 /v1)。', key:'AI API 密钥（脱敏显示；不改请保持原样，填新值才会覆盖）。',
  model:'AI 模型名。', backup_providers:'备用 AI 服务商 JSON（主服务失败时切换）。', batch:'AI 一次批量提问的题数，1=逐题。',
  min_interval:'AI 两次请求最小间隔(秒)，防限流。', image_mode:'题目含图片时的处理模式。', query_delay:'AI 单题补问延迟(秒)。',
  ocr_url:'验证码 OCR 服务地址（配合验证码自动通关）。', verbose:'是否输出详细日志。', color:'日志是否带颜色。'
};
const CFG_GROUP_DESC={
  zhs:'智慧树含知到视频课与 AI 智课两类：视频课易风控用低倍速+单线程；AI 智课可高倍速。',
  icve:'智慧职教刷课参数，倍速已锁定。',
  chaoxing:'学习通靠多线程提速，倍速锁定 1.0。',
  global:'通用限速/休息/夜间暂停等防风控行为，作用于所有平台。',
  homework:'作业提交相关策略。',
  bank:'题库、AI 答题与验证码自动通关。密钥类只显示掩码，留原样不覆盖。'
};
async function pageSettings(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3 style="margin:0">设置</h3><span class="spacer"></span><button class="btn sm" onclick="checkUpdate()">检查更新</button><button class="btn primary" onclick="saveCfg()">保存</button></div>
    <div class="desc small muted" style="margin:6px 0 14px;line-height:1.7">
      设置作用于全部账号，按平台分组。🔒 表示该项被锁定（防风控，不建议修改）；密钥类只显示掩码，<b>不改动就保持原样</b>，填新值才会覆盖。<br>
      各平台风控差异：学习通靠多线程（倍速锁 1.0）；知到视频单线程低倍速；AI 智课可高倍速。
    </div><div id="cfgList" class="empty">加载中…</div></div>`;
  const d=await api('/api/config'); const items=d.items||[];
  const PLAT_NAMES={zhs:'🌿 智慧树（zhs）',icve:'🎓 智慧职教（icve）',chaoxing:'📚 学习通（chaoxing）',
    global:'⚙️ 通用 / 限速行为',homework:'📝 作业',bank:'🧠 题库 / AI 答题 / 验证码'};
  const order=['zhs','icve','chaoxing','global','homework','bank'];
  const groups={}; items.forEach(f=>{(groups[f.platform||'global']=groups[f.platform||'global']||[]).push(f);});
  const keys=order.filter(k=>groups[k]).concat(Object.keys(groups).filter(k=>!order.includes(k)));
  const field=f=>`<div style="padding:8px 0;border-bottom:1px solid var(--stroke)">
    <div class="row"><label style="min-width:190px">${esc(f.label)}${f.locked?' 🔒':''}${f.secret?' <span class="small muted">(密钥)</span>':''}</label>
    ${f.type==='bool'?`<input type="checkbox" data-k="${esc(f.key)}" data-s="${esc(f.section)}" ${f.value==='true'?'checked':''} ${f.locked?'disabled':''}>`
      :`<input type="${f.secret?'password':'text'}" data-k="${esc(f.key)}" data-s="${esc(f.section)}" value="${esc(f.value)}" style="flex:1;padding:7px" ${f.locked?'disabled':''}${f.secret?' placeholder="不改请保持原样"':''}${f.key==='device_tag'?' list="deviceTagPresets"':''}>`}</div>
    ${CFG_DESC[f.key]?`<div class="small muted" style="margin-left:190px;margin-top:2px;line-height:1.4">${esc(CFG_DESC[f.key])}</div>`:''}
    </div>`;
  $('cfgList').className='';
  $('cfgList').innerHTML=keys.map(k=>`<div class="section" style="margin-bottom:20px">
    <h3 style="font-size:14px;color:var(--hi);border-left:3px solid var(--hi);padding-left:10px;margin-bottom:4px">${esc(PLAT_NAMES[k]||k)}</h3>
    ${CFG_GROUP_DESC[k]?`<div class="small muted" style="margin:0 0 8px 13px;line-height:1.5">${esc(CFG_GROUP_DESC[k])}</div>`:''}
    ${groups[k].map(field).join('')}
  </div>`).join('')+`<datalist id="deviceTagPresets">
    <option value="Chrome/131-Win64-PC01"></option>
    <option value="Chrome/130-Win64-Office02"></option>
    <option value="Edge/131-Win11-Laptop"></option>
    <option value="Chrome/131-MacBook-Pro"></option>
    <option value="Chrome/129-Win10-Study03"></option>
    <option value="Safari/17-iPad-Air"></option>
  </datalist>`;
}
async function saveCfg(){
  const items=[...document.querySelectorAll('#cfgList [data-k]')].map(el=>({section:el.dataset.s,key:el.dataset.k,value:el.type==='checkbox'?(el.checked?'true':'false'):el.value}));
  const d=await post('/api/config/save',{items}); toast(d.ok?`已保存 ${d.count} 项`:'保存失败');
}
// 通用信息弹窗（替代 confirm/toast，确保一定有可见反馈）。
function showInfoModal(title, html){
  let m=document.getElementById('infoModal');
  if(!m){ m=document.createElement('div'); m.id='infoModal'; document.body.appendChild(m); }
  m.style.cssText='display:grid;position:fixed;inset:0;background:rgba(0,0,0,.5);z-index:120;place-items:center';
  m.innerHTML=`<div class="card" style="width:min(440px,calc(100vw - 24px));max-height:90vh;overflow:auto">
    <h3 id="imTitle" style="margin-bottom:10px"></h3><div id="imBody" class="small" style="line-height:1.7"></div>
    <div class="row" style="justify-content:flex-end;margin-top:14px"><button class="btn primary" onclick="closeInfoModal()">知道了</button></div></div>`;
  document.getElementById('imTitle').textContent=title;
  document.getElementById('imBody').innerHTML=html;
}
function closeInfoModal(){ const m=document.getElementById('infoModal'); if(m) m.style.display='none'; }
async function checkUpdate(){
  const d=await api('/api/update/check');
  if(d.error){ showInfoModal('检查更新失败', '请求失败：'+esc(d.error)); return; }
  if(!d.ok){ showInfoModal('检查更新', '当前版本 <b>'+esc(d.current||'—')+'</b><br>'+esc(d.message||'暂无可用更新信息')+'。'); return; }
  if(d.hasUpdate){
    showInfoModal('发现新版本', `当前版本 <b>${esc(d.current)}</b>，最新版本 <b>${esc(d.latest)}</b>${d.name?'<br>'+esc(d.name):''}<div style="margin-top:12px"><button class="btn primary" onclick="window.open(${js(d.url||'')},'_blank');closeInfoModal()">前往下载</button></div>`);
  } else {
    showInfoModal('已是最新版本', `当前版本 <b>${esc(d.current)}</b>，已是最新。`);
  }
}

/* ---------- 手动题库 ---------- */
async function pageManual(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3 style="margin:0">手动题库</h3><span class="spacer"></span><button class="btn sm" onclick="pageManual()">↻</button></div>
    <div class="desc small muted">题库和 AI 都查不到时使用。题干支持关键字匹配。</div>
    <div class="row" style="gap:8px;margin:12px 0"><input id="mqT" placeholder="题目（完整或关键字）" style="flex:2;padding:8px"><input id="mqA" placeholder="答案" style="flex:1;padding:8px"><button class="btn primary" onclick="saveManual()">保存</button></div>
    <div id="mList"></div></div>`;
  const d=await api('/api/manual-answers'); const ans=d.answers||{}; const ks=Object.keys(ans);
  $('mList').innerHTML=ks.length?ks.map(k=>`<div class="row spread" style="padding:7px 0;border-bottom:1px solid var(--stroke)"><div style="flex:1"><div>${esc(k)}</div><div class="small muted">→ ${esc(ans[k])}</div></div><button class="btn sm danger" data-k="${esc(k)}" onclick="delManual(this.dataset.k)">删除</button></div>`).join(''):'<div class="empty">暂无手动答案</div>';
}
async function saveManual(){ const t=$('mqT').value.trim(),a=$('mqA').value.trim(); if(!t){toast('请填题目');return;} await post('/api/manual-answers/save',{title:t,answer:a}); pageManual(); }
async function delManual(k){ await post('/api/manual-answers/save',{title:k,answer:''}); pageManual(); }

/* ---------- 题库缓存 ---------- */
async function pageBankCache(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3 style="margin:0">题库缓存</h3><span class="spacer"></span><input id="bcQ" placeholder="搜索题干/答案" style="min-width:180px;padding:7px" oninput="renderBank()"><span class="small muted" id="bcN"></span><button class="btn sm" onclick="pageBankCache()">↻</button></div>
    <div class="desc small muted">刷课/做作业查过的题目答案会自动缓存，下次直接命中。</div><div id="bcList"></div></div>`;
  const d=await api('/api/bank-cache'); window._BANK=d.items||[]; renderBank();
}
function renderBank(){ const q=($('bcQ')?.value||'').toLowerCase(); const rows=(window._BANK||[]).filter(r=>(r.title||'').toLowerCase().includes(q)||(r.answer||'').toLowerCase().includes(q)); if($('bcN'))$('bcN').textContent=`${rows.length} 条`; if(!$('bcList'))return; $('bcList').innerHTML=rows.length?`<table><thead><tr><th>题干</th><th>答案</th><th>题型</th><th>来源</th></tr></thead><tbody>${rows.map(r=>`<tr><td>${esc(r.title)}</td><td>${esc(r.answer)}</td><td><span class="tag">${esc(r.qtype||'—')}</span></td><td class="small muted">${esc(r.account)}</td></tr>`).join('')}</tbody></table>`:'<div class="empty">暂无缓存</div>'; }

/* ---------- 主题 ---------- */
function initTheme(){ const t=localStorage.getItem('ch-theme')||'dark'; document.documentElement.dataset.theme=t; }
$('themeBtn')&&$('themeBtn').addEventListener('click',()=>{ const t=document.documentElement.dataset.theme==='dark'?'light':'dark'; document.documentElement.dataset.theme=t; localStorage.setItem('ch-theme',t); });

initTheme(); refresh();
