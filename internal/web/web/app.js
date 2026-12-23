// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

/* CourseHub Web SPA — 零依赖原生 JS */
const API = '';
let current = 'dashboard';
let selectedAccount = localStorage.getItem('ch-account')||'';
let ACCOUNTS = [];   // [{slug,name,...}]
const PLATS = [['zhs','智慧树/知到'],['icve','智慧职教'],['chaoxing','学习通']];
const platLabel = k => (PLATS.find(p=>p[0]===k)||[k,k])[1];
const platOptions = (sel='') => `<option value="" ${sel===''?'selected':''}>全部平台</option>`+PLATS.map(([v,n])=>`<option value="${v}" ${v===sel?'selected':''}>${n}</option>`).join('');
async function loadAccounts(){
  const d=await api('/api/accounts'); if(!Array.isArray(d.items)) return ACCOUNTS;
  ACCOUNTS=d.items;
  // 全局账号已不存在（被删除/改名/换数据目录）时清空选择，避免继续用陈旧 slug 过滤。
  if(selectedAccount&&!ACCOUNTS.some(a=>a.slug===selectedAccount)){
    selectedAccount=''; try{ localStorage.removeItem('ch-account'); }catch(e){} clearPageAccountOverrides();
  }
  return ACCOUNTS;
}
const accountOptions = (withAll=false) => (withAll?`<option value="">全部账号</option>`:'')+ACCOUNTS.map(a=>`<option value="${esc(a.slug)}" ${a.slug===selectedAccount?'selected':''}>${esc(a.name)}</option>`).join('');
function clearPageAccountOverrides(){ for(const k of ['courses','homework']){ try{ delete window['pageAccount_'+k]; }catch(e){ window['pageAccount_'+k]=undefined; } } }
function setAccount(v){
  selectedAccount=v; localStorage.setItem('ch-account',v);
  // 清掉页面级临时覆盖，课程/作业页重新跟随右上角全局账号。
  clearPageAccountOverrides();
  refresh();
}
const PAGES = [
  ['dashboard','总览','⌂','一切从这里开始，掌握全局'],
  ['platforms','平台登录','◉','所有账号的三平台登录状态与入口'],
  ['courses','课程','▤','三平台课程与章节进度'],
  ['homework','作业','✓','扫描、勾选、提交作业'],
  ['signin','签到','☑','学习通课堂签到 · 二维码模拟扫码提交'],
  ['tasks','队列池','⇄','任务队列与并发控制'],
  ['proxies','代理池','⇢','代理节点与健康检查'],
  ['schedules','计划任务','◷','定时与周期任务'],
  ['activity','任务动态','◈','所有账号的刷课与作业动态'],
  ['captchas','验证码','⚑','遇验证码暂停的任务，确认已过后继续'],
  ['settings','设置','⚙','答题来源与刷课参数'],
  ['banks','题库','▦','题库缓存 / 手动题库 / AI 题库 三合一'],
  ['changelog','更新日志','≡','版本更新记录'],
];

/** 页面级账号选择：默认跟随全局账号（''=未指定），可在页面内临时覆盖 */
function accountPicker(page, onchange){
  const cur=pageAcc(page); // 未单独选择时跟随右上角全局账号（全局为空则为全部账号）
  return `<div class="card account-picker" style="margin-bottom:16px;border-left:3px solid var(--hi)">
    <div class="row wrap account-picker-row" style="gap:10px">
      <b class="account-picker-title">选择账号</b>
      <select id="ap_${esc(page)}" style="min-width:240px;padding:8px 12px;font-size:15px" onchange="window[${js('pageAccount_'+page)}]=this.value;${onchange}()">
        <option value="" ${cur===''?'selected':''}>全部账号</option>
        ${ACCOUNTS.map(a=>`<option value="${esc(a.slug)}" ${a.slug===cur?'selected':''}>${esc(a.name)}</option>`).join('')}
      </select>
      <span class="small muted account-picker-hint">默认跟随右上角全局账号；选具体账号只看该账号</span>
    </div></div>`;
}
function pageAcc(page){
  // 页面内选择器可临时覆盖；未覆盖时跟随右上角全局账号，全局为空才显示全部账号。
  const key='pageAccount_'+page;
  if(Object.prototype.hasOwnProperty.call(window,key)) return window[key];
  return selectedAccount||'';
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
  const btn=([k,t,ic])=>`<button class="${k===current?'active':''}" onclick="go(${js(k)})"><span class="ic">${esc(ic)}</span><span>${esc(t)}</span></button>`;
  const footKeys=['settings','changelog']; // 设置/更新日志固定在侧栏底部（移动端并入底部标签栏末尾）
  $('nav').innerHTML = PAGES.filter(x=>!footKeys.includes(x[0])).map(btn).join('');
  const nf=$('navFoot'); if(nf) nf.innerHTML = PAGES.filter(x=>footKeys.includes(x[0])).map(btn).join('');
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
function go(k){ if(current==='signin'&&typeof stopSignCamera==='function') stopSignCamera(); if(window._taskTimer){clearInterval(window._taskTimer);window._taskTimer=null;} if(window._actTimer){clearInterval(window._actTimer);window._actTimer=null;} if(window._signWatchTimer){clearInterval(window._signWatchTimer);window._signWatchTimer=null;} if(k==='courses'||k==='homework') clearPageAccountOverrides(); current=k; renderNav(); refresh(); }

function refresh(){ renderNav(); loadAccounts().then(()=>renderTop()); const fn={dashboard:pageDashboard,platforms:pagePlatforms,courses:pageCourses,signin:pageSignin,homework:pageHomework,tasks:pageTasks,proxies:pageProxies,schedules:pageSchedules,activity:pageActivity,captchas:pageCaptchas,settings:pageSettings,banks:pageBanks,changelog:pageChangelog}[current]; fn&&fn(); api('/api/health').then(setHealthUI).catch(()=>{});
  api('/api/captchas').then(d=>updateCapBadge(d.pending||0)).catch(()=>{});
}
// 服务连接状态：右上角在线/离线 + 左下角「已连接 · v版本号」（原来左下角是写死的「连接中…」）。
function setHealthUI(h){
  const ok=h&&h.ok;
  const el=$('health'); if(el){ el.className='pill '+(ok?'ok':'err'); el.innerHTML=`<span class="dot"></span>${ok?'服务在线':'离线'}`; }
  const sf=$('sidefoot'); if(sf) sf.textContent = ok ? ('已连接' + (h&&h.version ? ' · v'+h.version : '')) : '未连接 · 服务离线';
}
function renderTop(){ const bar=document.querySelector('.top-actions'); if(!bar) return;
  let sel=bar.querySelector('#accSel');
  const opts=accountOptions(true);
  if(!sel){ sel=document.createElement('select'); sel.id='accSel'; sel.className='btn sm'; sel.onchange=e=>setAccount(e.target.value); bar.insertBefore(sel,bar.firstChild); }
  sel.innerHTML=opts; sel.value=selectedAccount; if(sel._cselect) syncCustomSelect(sel);
}

/* ---------- 总览 ---------- */
async function pageDashboard(){
  await loadAccounts(); // 先加载账号，否则下拉只剩"全部账号"
  $('content').innerHTML=`<div class="dash-acc-wrap"><b>当前账号</b>
      <select id="dashAcc" class="global-acc" onchange="setAccount(this.value)">${accountOptions(true)}</select></div>
    ${ACCOUNTS.length===0?`<div class="card" style="margin-bottom:16px;border-left:3px solid var(--hi)">
      <div class="row spread wrap" style="gap:12px"><div><b style="font-size:16px">还没有账号</b><div class="small muted" style="margin-top:4px">账号由你自行创建；创建后登录态与配置独立保存。也可以先前往「平台登录」页再新建。</div></div>
      <div class="row wrap" style="gap:8px"><button class="btn primary" onclick="newAccountPrompt()">＋ 新建账号</button><button class="btn" onclick="go('platforms')">平台登录</button></div></div></div>`:''}
    <div class="grid g4" id="metrics"></div><div class="section" id="dash2"></div>`;
  const da=$('dashAcc'); if(da){ da.value=selectedAccount; if(da._cselect) syncCustomSelect(da); }
  const [tq,ac,bank,ai]=await Promise.all([
    api('/api/tasks'),api('/api/accounts'),
    api('/api/bank-cache').catch(()=>({count:0})),
    api('/api/ai-answers').catch(()=>({answers:{}})),
  ]);
  const accounts=ac.items||[];
  const loggedCount=accounts.filter(a=>a.zhs||a.icve||a.chaoxing).length;
  const aiCount=Object.keys(ai.answers||{}).length;
  const qm=queueMetricValues(tq.stats);
  $('metrics').innerHTML=[
    ['已登录账号', loggedCount+'/'+accounts.length, '共 '+accounts.length+' 个档案'],
    ['队列任务', qm[0], qm[1], 'metricQueue'],
    ['题库缓存', bank.count??0, '已缓存题目答案'],
    ['AI 题库', aiCount, 'AI 答过的题'],
  ].map(([l,v,f,id])=>`<div class="card metric"${id?` id="${id}"`:''}><div class="label">${l}</div><div class="val">${esc(v)}</div><div class="foot">${esc(f)}</div></div>`).join('');
  $('dash2').innerHTML=`<div class="card" id="progCard"></div><div class="card"><h3>快速开始</h3><div class="desc">常用操作一步到位</div>
    <div class="row wrap" style="gap:8px"><button class="btn primary" onclick="go('platforms')">平台登录</button><button class="btn" onclick="go('courses')">课程</button><button class="btn" onclick="go('homework')">作业</button><button class="btn" onclick="go('tasks')">队列</button><button class="btn" onclick="go('settings')">设置</button><button class="btn" onclick="go('banks')">题库</button></div></div>`;
  renderProgCard(tq.items||[]);
  if(window._progTimer)clearInterval(window._progTimer);
  window._progTimer=setInterval(()=>{if(current!=='dashboard')return;api('/api/tasks').then(d=>{if(!d)return;renderProgCard(d.items||[]);if(d.stats){const [v,f]=queueMetricValues(d.stats);const card=$('metricQueue');if(card){const ve=card.querySelector('.val'),fe=card.querySelector('.foot');if(ve)ve.textContent=v;if(fe)fe.textContent=f;}}});},2000);
}
// 总览「队列任务」只反映当前活跃任务（运行中+排队中）；历史已完成/失败/取消不纳入当前队列。
function queueMetricValues(stats){
  const running=Number((stats&&stats.running)||0), queued=Number((stats&&stats.queued)||0);
  return [running+queued, `运行中 ${running} · 排队中 ${queued}`];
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
  if(hasWp){
    const qs=wp.questions||[], total=wp.total||qs.length, done=wp.done||0;
    const qPct=total?Math.round(done/total*100):0;
    const stTag=s=>s==='已答'?'ok':s==='无答案'?'err':(s==='待答'||s==='取题中'||s==='答题中')?'warn':'';
    h+=`<div style="margin-top:10px;border-top:1px solid var(--stroke);padding-top:8px">
      <div class="row spread"><span class="small muted">📝 ${esc(wp.title||'')} · ${esc(wp.phase||'')}</span><span class="small">第 ${done}/${total} 题</span></div>
      <div class="bar" style="margin:6px 0"><i style="width:${qPct}%"></i></div>
      ${qs.map(q=>`<div style="margin:5px 0;padding:5px 7px;background:var(--surface);border-radius:6px;display:flex;gap:6px;align-items:flex-start">
        <span class="tag ${stTag(q.status)}" style="flex-shrink:0">${q.idx||''} ${esc(q.status||'待答')}</span>
        <div style="flex:1;min-width:0"><div class="small" style="word-break:break-all">${esc(q.title||'')}</div><div class="small muted">→ ${esc(q.answer||'待答')}${q.src?' · '+esc(q.src):''}</div></div>
      </div>`).join('')}</div>`;
  }
  return multi?`<div class="card" style="margin:8px 0;padding:10px;border:1px solid var(--stroke);border-radius:8px">${h}</div>`:h;
}

/* ---------- 平台登录（所有账号卡片） ---------- */
let PLAT_STATUS=[];  // 验证结果缓存：每项 {slug,name,zhs,icve,chaoxing}
let CX_NICKNAMES={}; // slug -> 学习通账号昵称
let ZHS_NICKNAMES={}; // slug -> 智慧树/知到账号昵称（CASLOGC.realName）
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
  // 平台登录页的当前标记只跟随右上角全局账号；选择“全部账号”(selectedAccount='')时一个都不标记。
  const activeSlug=selectedAccount||'';
  const cards=ACCOUNTS.map(a=>{
    const st=statusMap[a.slug];
    const verified=!!st;
    const source=verified?st:a;
    const row=(key,n)=>{
      const name=(key==='chaoxing'?CX_NICKNAMES[a.slug]:key==='zhs'?ZHS_NICKNAMES[a.slug]:'')||'';
      const nick=name?` <span class="small muted">(${esc(name)})</span>`:'';
      return `<div class="row spread wrap platform-row" style="padding:8px 0;border-bottom:1px solid var(--stroke)">
      <span>${n}${nick}</span><div class="row" style="gap:8px">${stateBadge(source[key],verified)}
      <button class="btn sm" onclick="openLogin(${js(key)},${js(n)},${js(a.slug)})">登录</button></div></div>`;
    };
    return `<div class="card platform-card"><div class="row spread wrap platform-card-head">
      <div><h3 style="margin:0;display:inline">${esc(a.name)}</h3>
        <span class="small muted"> ${esc(a.slug)}</span></div>
      <div class="row wrap platform-actions" style="gap:6px">
        ${a.slug===activeSlug?'<span class="tag hi">当前</span>':`<button class="btn sm" onclick="switchAccount(${js(a.slug)})">切换</button>`}
        <button class="btn sm" onclick="refreshAccount(${js(a.slug)})" title="刷新该账号三平台状态">刷新</button>
        <button class="btn sm" onclick="renameAccount(${js(a.slug)},${js(a.name)})" title="重命名账号（登录态不受影响）">改名</button>
        <button class="btn sm danger" onclick="deleteAccount(${js(a.slug)})" title="删除账号">删</button>
      </div></div>
      ${row('zhs','智慧树/知到')}${row('icve','智慧职教')}${row('chaoxing','学习通')}</div>`;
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
  clearPageAccountOverrides();
  toast('已切换到 '+slug); refresh();
}
async function deleteAccount(slug){
  if(!confirm('删除账号 '+slug+'？它的登录态和配置会一起删除。')) return;
  await post('/api/accounts/delete',{slug});
  selectedAccount=''; localStorage.removeItem('ch-account');
  clearPageAccountOverrides();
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
  let m=document.getElementById('accountModal');
  if(!m){ m=document.createElement('div'); m.id='accountModal'; document.body.appendChild(m); }
  m.style.cssText='display:grid;position:fixed;inset:0;background:rgba(15,23,42,.55);backdrop-filter:blur(4px);z-index:130;place-items:center;padding:16px';
  m.innerHTML=`<div class="card" style="width:min(460px,100%);max-width:100%;box-shadow:var(--shadow)">
    <div class="eyebrow">ACCOUNT</div>
    <h3 style="font-size:19px;margin:2px 0 6px">新建账号</h3>
    <div class="desc" style="margin-bottom:14px">账号由你自行创建；登录态与配置会独立保存在该账号档案中。</div>
    <input id="newAccName" type="text" placeholder="输入账号名称，例如：我的学习号" autocomplete="off" style="width:100%" onkeydown="if(event.key==='Enter')createAccountFromModal()">
    <div class="row" style="justify-content:flex-end;gap:8px;margin-top:16px">
      <button class="btn" onclick="closeAccountModal()">取消</button>
      <button class="btn primary" onclick="createAccountFromModal()">创建账号</button>
    </div></div>`;
  setTimeout(()=>{ const el=$('newAccName'); if(el) el.focus(); }, 30);
}
function closeAccountModal(){ const m=document.getElementById('accountModal'); if(m) m.remove(); }
async function createAccountFromModal(){
  const el=$('newAccName'); const name=((el&&el.value)||'').trim();
  if(!name){ toast('请输入账号名称'); if(el) el.focus(); return; }
  const d=await post('/api/accounts/create',{name});
  if(d&&d.slug){
    closeAccountModal();
    selectedAccount=d.slug;
    try{ localStorage.setItem('ch-account',d.slug); }catch(e){}
    clearPageAccountOverrides();
    await post('/api/accounts/switch',{slug:d.slug});
    toast('已创建账号：'+d.slug);
    refresh();
  }else{
    toast('创建失败：'+((d&&(d.error||d.message))||''));
    if(el) el.focus();
  }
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
  if(plat==='zhs'){
    body=`<div class="row" style="gap:8px;margin-bottom:10px"><button class="btn sm primary" id="zhsTabQr" onclick="zhsTab('qr')">扫码登录</button><button class="btn sm" id="zhsTabSlider" onclick="zhsTab('slider')">滑块验证助手</button></div>
      <div id="zhsQrBox"><p class="small muted">用智慧树/知到 APP 扫一扫下方二维码</p><div style="text-align:center"><img id="lmQr" style="width:220px;height:220px"></div><p id="lmMsg" class="small muted">正在生成二维码…</p></div>
      <div id="zhsSliderBox" style="display:none">
        <p class="small muted" style="line-height:1.7">刷课/作业提示"滑块验证"时按下面步骤操作：<br>
        1. 点下方按钮打开智慧树/知到官方页面<br>
        2. 在官方页面登录并完成滑块验证<br>
        3. 按 F12 → Application/应用 → Cookies → 复制 <code>zhihuishu.com</code> 下的全部 Cookie（或 Network 里任意请求的 Cookie 请求头）<br>
        4. 粘贴到下方，点"导入并验证"</p>
        <div class="row" style="gap:8px;margin:10px 0"><button class="btn sm" onclick="window.open('https://studyh5.zhihuishu.com/','_blank')">打开智慧树/知到官方页</button></div>
        <textarea id="zhsCookie" placeholder="粘贴 Cookie（JSON 数组或 k=v;k=v 串）" style="width:100%;min-height:90px"></textarea>
        <div class="row" style="gap:8px;margin-top:8px"><button class="btn primary" onclick="importZhsCookie()">导入并验证</button></div>
      </div>`;
  } else if(plat==='icve'){
    // 智慧职教：官方二维码 / 账号密码 / token 三种入口
    body=`<div class="row wrap" style="gap:8px;margin-bottom:10px"><button class="btn sm primary" id="icveTabQr" onclick="icveTab('qr')">扫码登录</button><button class="btn sm" id="icveTabPwd" onclick="icveTab('pwd')">账号密码</button><button class="btn sm" id="icveTabTok" onclick="icveTab('token')">Token</button></div>
      <div id="icveQrBox"><p class="small muted">用微信或智慧职教 APP 扫一扫下方二维码，并在手机确认登录</p><div style="text-align:center"><img id="lmQr" style="width:220px;height:220px"></div><p id="lmMsg" class="small muted">正在生成二维码…</p></div>
      <div id="icvePwdBox" style="display:none"><input id="icveUser" placeholder="账号（学号/手机号）" style="width:100%;margin-bottom:8px"><input id="icvePass" type="password" placeholder="密码" style="width:100%;margin-bottom:8px"><button class="btn primary" onclick="doIcvePwd()">登录</button><p class="small muted" style="margin-top:8px">若账号触发平台滑块验证，请改用扫码登录。</p></div>
      <div id="icveTokBox" style="display:none"><p class="small muted">也可从浏览器 F12 执行 <code>localStorage.getItem('token')</code> 取得 token 粘贴到下方。</p>
        <textarea id="icveTok" placeholder="粘贴 sso token"></textarea>
        <button class="btn primary" style="margin-top:10px" onclick="doIcveToken()">保存 token</button></div>`;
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
  else if(plat==='icve') startQr('icve');
}
function icveTab(t){
  const boxes={qr:$('icveQrBox'),pwd:$('icvePwdBox'),token:$('icveTokBox')};
  for(const k in boxes){ if(boxes[k]) boxes[k].style.display=k===t?'':'none'; }
  const tabs={qr:$('icveTabQr'),pwd:$('icveTabPwd'),token:$('icveTabTok')};
  for(const k in tabs){ if(tabs[k]) tabs[k].className='btn sm '+(k===t?'primary':''); }
  if(t==='qr' && !window._qrTimer){ startQr('icve'); }
  if(t!=='qr' && window._qrTimer){ clearInterval(window._qrTimer); window._qrTimer=null; }
}
function zhsTab(t){
  const q=$('zhsQrBox'), s=$('zhsSliderBox'); if(!q||!s) return;
  q.style.display=t==='qr'?'':'none'; s.style.display=t==='slider'?'':'none';
  $('zhsTabQr').className='btn sm '+(t==='qr'?'primary':''); $('zhsTabSlider').className='btn sm '+(t==='slider'?'primary':'');
  if(t==='qr'){ const img=$('lmQr'); if(img && !img.src) startQr('zhs'); }
  if(t==='slider'){ if(window._qrTimer){clearInterval(window._qrTimer);window._qrTimer=null;} }
}
async function importZhsCookie(){
  const text=($('zhsCookie')?.value||'').trim(); if(!text){ toast('请先粘贴 Cookie'); return; }
  const d=await post('/api/qrlogin/import',{slug:window._loginSlug||'default',platform:'zhs',text});
  if(!d.ok){ toast('导入失败：'+(d.message||'')); return; }
  toast('已导入 '+d.count+' 项 Cookie，正在验证…');
  const v=await api('/api/accounts/verify?account='+encodeURIComponent(window._loginSlug||'default'));
  const items=v.items||[]; PLAT_STATUS=PLAT_STATUS.filter(r=>r.slug!==(window._loginSlug||'default')).concat(items);
  await loadAccounts(); loadNicknames().then(()=>renderPlatCards()); renderPlatCards();
  if((items[0]||{}).zhs==='VALID'){ closeLogin(); toast('智慧树/知到登录态已恢复'); }
  else toast('已导入，但状态仍为 '+((items[0]||{}).zhs||'未知')+'，请确认 Cookie 完整');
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
function qrTextDataURL(text){
  if(!window.QR||typeof window.QR.encode!=='function') throw new Error('二维码编码库未加载');
  const qr=window.QR.encode(text,'M');
  const quiet=4, scale=Math.max(4,Math.floor(240/(qr.size+quiet*2)));
  const w=(qr.size+quiet*2)*scale;
  const cv=document.createElement('canvas'); cv.width=w; cv.height=w;
  const ctx=cv.getContext('2d'); ctx.fillStyle='#fff'; ctx.fillRect(0,0,w,w); ctx.fillStyle='#000';
  for(let y=0;y<qr.size;y++) for(let x=0;x<qr.size;x++) if(qr.modules[y][x]) ctx.fillRect((x+quiet)*scale,(y+quiet)*scale,scale,scale);
  return cv.toDataURL('image/png');
}
function paintLoginQr(plat,raw,force){
  const img=$('lmQr'); if(!img||!raw) return;
  if(!force && img.dataset.qr===String(raw) && img.style.opacity!=='0.35') return;
  try{
    if(plat==='icve'){ img.src=qrTextDataURL(String(raw)); }
    else { img.src='data:image/png;base64,'+raw; }
    img.dataset.qr=String(raw); img.style.opacity='1';
  }catch(e){ toast('二维码渲染失败：'+(e.message||e)); }
}
async function startQr(plat){
  const d=await post('/api/qrlogin/start',{slug:window._loginSlug,platform:plat});
  if(!d.id){ showQrRetry(plat,d.error||d.message||'二维码生成失败'); return; }
  if(d.qr) paintLoginQr(plat,d.qr,true);
  window._loginPlat=plat;
  setQrMsg(plat,plat==='icve'?'微信/智慧职教 APP 扫码后请在手机确认（过期可点右侧刷新）':'扫码后请在手机确认（二维码过期可点右侧刷新）');
  if(window._qrTimer) clearInterval(window._qrTimer);
  window._qrTimer=setInterval(async()=>{
    const st=await api('/api/login/poll?platform='+plat+'&id='+d.id);
    if(st.qr) paintLoginQr(plat,st.qr,false);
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
  const d=await post('/api/login/password',{platform:'chaoxing',slug:window._loginSlug,username:$('cxUser').value,password:$('cxPass').value});
  toast(d.message||'');
  if(d.ok){
    const slug=window._loginSlug; closeLogin();
    try{ const v=await api('/api/accounts/verify?account='+encodeURIComponent(slug));
      PLAT_STATUS=PLAT_STATUS.filter(r=>r.slug!==slug).concat(v.items||[]); }catch(e){ PLAT_STATUS=[]; }
    await loadNicknames(); refresh();
  }
}
async function doIcvePwd(){
  const user=($('icveUser')?.value||'').trim(), pass=$('icvePass')?.value||'';
  if(!user||!pass){ toast('请输入账号和密码'); return; }
  const d=await post('/api/login/password',{platform:'icve',slug:window._loginSlug,username:user,password:pass});
  toast(d.message||(d.ok?'登录成功':'登录失败'));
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
  // 等账号列表就绪再渲染账号选择器，避免刚重启/首次进入时 ACCOUNTS 为空导致选择器无选项、
  // 进而 pageAcc 落到错误账号、缓存读不到。
  if(!ACCOUNTS.length){ try{ await loadAccounts(); }catch(e){} }
  $('content').innerHTML=accountPicker('courses','renderCourseBody')+'<div id="cBody"></div>';
  renderCourseBody();
}
function renderCourseBody(){
  const plat=getFilter('cPlat','all'), undone=getFilter('cUndone','1');
  $('cBody').innerHTML=`<div class="card"><div class="toolbar">
    <select id="cPlat" onchange="saveFilter('cPlat',this.value)"><option value="all">全部课程</option>${PLATS.map(([v,n])=>`<option value="${v}" ${v===plat?'selected':''}>${n}</option>`).join('')}</select>
    <label class="small muted"><input type="checkbox" id="cUndone" ${undone==='1'?'checked':''} onchange="saveFilter('cUndone',this.checked?'1':'0');renderCoursesLocal()"> 只看未完成</label>
    <button class="btn sm" id="cShowEmptyBtn" onclick="toggleEmptyCourses()">${SHOW_EMPTY_COURSES?'隐藏无任务课程':'显示无任务课程'}</button>
    <button class="btn primary" id="cRescanBtn" onclick="loadCourses(false)" title="重新扫描并保存到服务端">重新扫描</button>
    <button class="btn" id="cLoadBtn" onclick="loadCourses(true)">读缓存</button>
    <span class="spacer"></span><span class="small muted" id="cCount"></span>
  </div><div id="cList"><div class="empty">正在读取缓存…</div></div></div>`;
  // 进入页面先读服务端缓存（秒回），不触发重新扫描
  loadCourses(true);
}
let COURSE_ROWS=[];
let COURSE_TASKPOINTS=[];
let _courseLoadSeq=0; // 防竞态：丢弃过期的异步加载结果
let SHOW_EMPTY_COURSES=false; // 无视频任务课程默认隐藏，点「显示无任务课程」才显示
async function loadCourses(cached){
  const seq=++_courseLoadSeq;
  const btn=cached?$('cLoadBtn'):$('cRescanBtn');
  if(btn){btn.disabled=true;btn.textContent=cached?'读取中…':'扫描中…';}
  const platEl=$('cPlat');
  if(!platEl) return; // DOM 还没就绪，忽略
  const plat=platEl.value;
  const list=$('cList'); if(!list) return;
  list.innerHTML=`<div class="empty">${cached?'读取缓存中…':'正在重新扫描课程（可能较慢）…'}</div>`;
  const acc=pageAcc('courses');
  // 默认始终带章节进度（deep=1），无需用户勾选。
  let url=`/api/courses?platform=${plat}&deep=1`+(cached?'&cached=1':'');
  if(acc) url+=`&account=${encodeURIComponent(acc)}`;
  let tpUrl=`/api/course/taskpoints?cached=${cached?'1':'0'}`+(acc?`&account=${encodeURIComponent(acc)}`:'');
  let d, tpd={items:[],count:0};
  try{ [d,tpd]=await Promise.all([api(url),api(tpUrl).catch(()=>({items:[],count:0}))]); }catch(e){ if(seq!==_courseLoadSeq)return; list.innerHTML=`<div class="empty">加载失败：${esc(e.message||'网络错误')}</div>`; return; }
  if(seq!==_courseLoadSeq) return; // 已有更新的加载，丢弃本次结果
  if(btn){btn.disabled=false;btn.textContent=cached?'读缓存':'重新扫描';}
  if(d.error){ list.innerHTML=`<div class="empty">加载失败：${esc(d.message||d.error)}</div>`; return; }
  COURSE_ROWS=d.courses||[];
  COURSE_TASKPOINTS=Array.isArray(tpd.items)?tpd.items:[];
  renderCoursesLocal();
}
// 可勾选刷课：除"明确全部完成"(total>0 且 done>=total)外都可选。
// 新部署/未加载章节进度时 total=0，课程仍应可勾选（刷课本来就是去扫视频），
// 之前 total>0 才给勾选导致别人部署后看不到勾选框。
function brushable(r){ return !(Number(r.total)>0 && Number(r.done)>=Number(r.total)); }
// 无视频任务课程：total=0 或状态为「无视频任务」；默认不显示。
function isNoTaskCourse(r){ return Number(r.total)===0 || String(r.status||'').includes('无视频任务'); }
function courseOwner(r){ return r.account||pageAcc('courses')||''; }
function tpCourseKey(tp){ return String(tp.courseKey||(tp.extra&&tp.extra.courseId)||''); }
function taskpointsForCourse(r){
  const owner=courseOwner(r), key=String(r.key||'');
  return (COURSE_TASKPOINTS||[]).filter(tp=>tpCourseKey(tp)===key && (!tp.account || tp.account===owner));
}
function tpCategoryLabel(cat){ return cat==='teacher'?'老师布置':cat==='other'?'其他内容':'老师布置'; }
function isTaskPointHomework(r){ return r && r.platform==='chaoxing' && (r.category==='taskpoint' || String(r.key||'').startsWith('cx:')); }
function hwCategory(r){ if(!r) return 'teacher'; if(r.category) return r.category; if(String(r.key||'').startsWith('cx:')) return 'taskpoint'; if(String(r.key||'').startsWith('cxhw:')) return 'teacher'; if(r.platform==='icve') return 'other'; return 'teacher'; }
function toggleEmptyCourses(){
  SHOW_EMPTY_COURSES=!SHOW_EMPTY_COURSES;
  const b=$('cShowEmptyBtn'); if(b) b.textContent=SHOW_EMPTY_COURSES?'隐藏无任务课程':'显示无任务课程';
  renderCoursesLocal();
}
function renderCoursesLocal(){
  const undone=$('cUndone').checked;
  // 「只看未完成」只显示确有未完成任务点的课（total>0 且 done<total）；
  // 无视频任务(total=0)/已全部完成(done>=total)都不算未完成。
  const base=undone ? COURSE_ROWS.filter(brushable) : COURSE_ROWS;
  const hiddenCount=SHOW_EMPTY_COURSES ? 0 : base.filter(isNoTaskCourse).length;
  const rows=SHOW_EMPTY_COURSES ? base : base.filter(r=>!isNoTaskCourse(r));
  $('cCount').textContent=`共 ${rows.length} / ${COURSE_ROWS.length} 门` + (hiddenCount?`（已隐藏 ${hiddenCount} 门无任务）`:'');
  const batchBtn=`<button class="btn primary" style="margin-bottom:12px" onclick="queueBrushBatch()">批量刷课（勾选的课程）</button>`;
  if(!rows.length){
    let hint;
    if(COURSE_ROWS.length===0) hint='<div class="empty">还没有课程缓存。请先点「重新扫描」拉取课程，之后即可勾选刷课。</div>';
    else if(hiddenCount>0) hint=`<div class="empty">当前筛选下没有可刷课程（另有 ${hiddenCount} 门无任务课程已隐藏，可点「显示无任务课程」查看）</div>`;
    else hint='<div class="empty">没有符合条件的课程（当前筛选下）</div>';
    $('cList').innerHTML=hint+batchBtn; return;
  }
  const allAccounts=pageAcc('courses')==='';
  // 每项带 COURSE_ROWS 索引，全部账号下不同账号同 key 也不串位。
  const indexed=rows.map(r=>({r,idx:COURSE_ROWS.indexOf(r)}));
  const courseRow=it=>{const r=it.r; const can=brushable(r); const tps=taskpointsForCourse(r); return `<tr><td class="cck" data-label="">${can?`<input type="checkbox" class="cchk" aria-label="选择课程" value="${it.idx}" onchange="updateFabCount()">`:''}</td><td class="cname" data-label="课程">${esc(r.name)}${tps.length?` <span class="tag hi" title="属于课程章节任务点，独立统计，不重复计入章节进度">任务点作业 ${tps.length}</span>`:''}</td><td data-label="平台"><span class="tag">${esc(r.platform_name||platLabel(r.platform))}</span></td>
    <td class="cprog" data-label="进度"><div class="row"><div class="bar" style="flex:1"><i style="width:${Math.round(r.pct||0)}%"></i></div><span class="small muted">${r.done}/${r.total}</span></div></td>
    <td data-label="状态"><span class="tag ${r.status&&r.status.includes('已完成')?'ok':''}">${esc(r.status)}</span></td>
    <td class="cact"><div class="row wrap" style="gap:5px">${can?`<button class="btn sm" onclick="queueBrush(${js(r.platform)},${js(r.key)},${js(r.name)},${js(r.account||'')})">刷课</button>`:''}${tps.length?`<button class="btn sm" onclick="queueCourseTaskpoints(${js(r.platform)},${js(r.key)},${js(courseOwner(r))},${js(r.name)})">答任务点</button>`:''}</div></td></tr>`;};
  const table=items=>`<table class="courseTable"><thead><tr><th>${items.some(it=>brushable(it.r))?'<input type="checkbox" aria-label="全选本课程" onchange="this.closest(\'table\').querySelectorAll(\'.cchk\').forEach(c=>c.checked=this.checked);updateFabCount()">':''}</th><th>课程</th><th>平台</th><th style="width:180px">进度</th><th>状态</th><th></th></tr></thead><tbody>${items.map(courseRow).join('')}</tbody></table>`;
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
  $('cList').innerHTML=batchBtn+body+renderCourseTaskPointPanel();
  updateFabCount();
}
function renderCourseTaskPointPanel(){
  const tps=COURSE_TASKPOINTS||[];
  if(!tps.length) return '';
  const rows=tps.map((tp,i)=>{
    const owner=tp.account||pageAcc('courses')||'';
    const who=tp.accountName?`${tp.accountName} · `:'';
    return `<tr><td><input type="checkbox" class="tchk" value="${i}" ${tp.platform==='zhs'?'disabled':''}></td><td>${esc(who)}${esc(tp.course||'')}</td><td>${esc(tp.name||'')}</td><td><span class="tag">${esc(tp.state||'待完成')}</span></td></tr>`;
  }).join('');
  return `<details class="card" style="margin-top:14px" ${tps.length<=12?'open':''}>
    <summary style="cursor:pointer"><b>📝 刷课任务点作业（题库 / AI 自动答题）</b> <span class="tag hi">${tps.length} 项待答</span></summary>
    <div class="small muted" style="margin:8px 0">这类题目属于课程章节任务点（如章节测验/章节检测），只在这里显示，不计入「老师布置的作业」，也不重复计入上方章节完成数。刷课时会自动作答；也可单独勾选后自动答题（题库→手动题库→AI题库→AI实时）。</div>
    <div class="row wrap" style="gap:6px;margin-bottom:8px">
      <button class="btn sm" onclick="selectAllTaskPoints(true)">全选</button>
      <button class="btn sm" onclick="selectAllTaskPoints(false)">清空</button>
      <button class="btn sm primary" onclick="queueSelectedTaskpoints()">▶ 自动答所选任务点作业</button>
    </div>
    <div style="max-height:340px;overflow:auto"><table><thead><tr><th></th><th>账号 / 课程</th><th>任务点作业</th><th>状态</th></tr></thead><tbody>${rows}</tbody></table></div>
  </details>`;
}
function selectAllTaskPoints(all){ document.querySelectorAll('.tchk').forEach(c=>{ if(!c.disabled) c.checked=!!all; }); }
async function queueTaskpoints(items){
  if(!items||!items.length){ toast('请先勾选任务点作业'); return; }
  const byAcc=Object.create(null);
  items.forEach(tp=>{ const acc=tp.account||pageAcc('courses')||''; (byAcc[acc]=byAcc[acc]||[]).push(tp); });
  let ok=0, errs=[];
  for(const [acc,list] of Object.entries(byAcc)){
    const keys=list.map(x=>x.key);
    const payload=list.map(x=>({key:x.key,name:x.name,state:x.state,course:x.course,platform:'chaoxing',extra:x.extra||{}}));
    const d=await post('/api/tasks/submit',{action:'doTaskPointHomework',platform:'chaoxing',account:acc,name:'任务点作业 '+keys.length+' 项'+(acc?' · '+acc:''),keys,items:payload});
    if(d&&d.task_id) ok++; else errs.push((d&&(d.error||d.message))||'提交失败');
  }
  if(ok){ toast(`已加入任务点作业队列 ${ok} 个任务`+(errs.length?'；'+errs.length+' 个失败':'')); go('tasks'); }
  else toast(errs[0]||'任务点作业提交失败');
}
function queueCourseTaskpoints(platform,key,account,name){
  const items=(COURSE_TASKPOINTS||[]).filter(tp=>tpCourseKey(tp)===String(key) && (!tp.account || tp.account===(account||pageAcc('courses')||'')));
  queueTaskpoints(items);
}
function queueSelectedTaskpoints(){
  const items=[...document.querySelectorAll('.tchk:checked')].map(c=>COURSE_TASKPOINTS[Number(c.value)]).filter(Boolean);
  queueTaskpoints(items);
}
async function queueBrush(plat,key,name,account){
  // 全部账号视图下每行带自己的 account，优先用它，避免刷错账号。
  const acc=account||pageAcc('courses');
  const d=await post('/api/tasks/submit',{action:'brush',name:'刷课 '+name,platform:plat,keys:[key],account:acc});
  if(d.task_id){ toast('已加入队列：'+d.task_id); go('tasks'); }
  else toast(d.error||'提交失败');
}
// 批量刷课：每门课提交为独立任务，可逐门取消；同账号由队列串行，不同账号互不阻塞。
async function queueBrushBatch(){
  const idxs=[...document.querySelectorAll('.cchk:checked')].map(c=>Number(c.value));
  if(!idxs.length){ toast('请先勾选课程'); return; }
  const picked=idxs.map(i=>COURSE_ROWS[i]).filter(Boolean).filter(brushable);
  let ok=0; const errs=[];
  // 每门课提交为独立任务：队列可逐门取消，同账号由队列串行，不同账号互不阻塞。
  for(const r of picked){
    const acc=r.account||pageAcc('courses')||'';
    const d=await post('/api/tasks/submit',{action:'brush',name:'刷课 '+r.name,platform:r.platform,keys:[r.key],account:acc});
    if(d.task_id) ok++; else errs.push(d.error||'提交失败');
  }
  if(ok){ toast(`已加入队列 ${ok} 个任务`+(errs.length?'；'+errs.length+' 门被拒：'+errs[0]:'')); go('tasks'); }
  else toast(errs[0]||'提交失败');
}

/* ---------- 作业 ---------- */
let HW_ROWS=[];
async function pageHomework(){
  if(!ACCOUNTS.length){ try{ await loadAccounts(); }catch(e){} }
  $('content').innerHTML=accountPicker('homework','renderHomeworkBody')+'<div id="hBody"></div>';
  renderHomeworkBody();
}
function renderHomeworkBody(){
  const plat=getFilter('hPlat',''), undone=getFilter('hUndone','1');
  $('hBody').innerHTML=`<div class="card"><div class="toolbar">
    <select id="hPlat" onchange="saveFilter('hPlat',this.value)">${platOptions(plat)}</select>
    <select id="hKind" onchange="renderHomework()" title="作业分类"><option value="all">老师布置 + 其他内容</option><option value="teacher">老师布置的作业</option><option value="other">其他内容</option></select>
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
  // 学习通章节任务点作业归课程界面，作业页只保留老师布置的作业或其他内容（兼容旧缓存里的 cx: 记录）
  HW_ROWS=(d.items||[]).filter(r=>!isTaskPointHomework(r));
  renderHomework();
}
// 可本地作答：智慧树/知到作业 + 学习通老师布置的课程作业（cxhw:）；章节任务点作业在课程界面作答。
function isHwSelectable(r){
  if(r.platform==='zhs') return true;
  if(r.platform==='chaoxing') return String(r.key||'').startsWith('cxhw:');
  return false;
}
function toggleHwGroup(gkey){
  if(!window._hwOpen) window._hwOpen={};
  window._hwOpen[gkey]=!window._hwOpen[gkey];
  renderHomework();
}
function renderHomework(){
  let rows=HW_ROWS.slice().filter(r=>!isTaskPointHomework(r));
  const kind=$('hKind')?$('hKind').value:'all';
  if(kind!=='all') rows=rows.filter(r=>hwCategory(r)===kind);
  if($('hUndone').checked) rows=rows.filter(r=>!(r.state&&(r.state.includes('已完成')||r.state.includes('已提交'))));
  $('hCount').textContent=`共 ${rows.length} 项 / ${HW_ROWS.length} 项`;
  if(!rows.length){ $('hList').innerHTML='<div class="empty">没有作业</div>'; return; }
  const allAccounts=pageAcc('homework')==='';
  // 分组标题统一带平台前缀（智慧树/知到课程名自带 [知到]，学习通/职教没有，这里补齐保持一致）。
  const groupTitle=(course,items)=>{
    const p=items&&items[0]&&items[0].r?items[0].r.platform:'';
    const tag=p?`<span class="tag" style="margin-right:6px">${esc(platLabel(p))}</span>`:'';
    const clean=String(course||'').replace(/^\[知到\]\s*/,'').replace(/^\[学习通\]\s*/,'').replace(/^\[智慧职教\]\s*/,'');
    return tag+esc(clean);
  };
  const hwTable=items=>`<table class="hwTable"><thead><tr><th>${items.some(it=>isHwSelectable(it.r))?'<input type="checkbox" aria-label="全选" onchange="this.closest(\'table\').querySelectorAll(\'.hck\').forEach(c=>c.checked=this.checked);updateFabCount()">':''}</th><th>作业</th><th>平台</th><th>状态</th></tr></thead><tbody>
    ${items.map(it=>{const r=it.r; const cat=hwCategory(r); return `<tr><td class="hw-check" data-label="选择">${isHwSelectable(r)?`<input type="checkbox" class="hck" aria-label="选择作业" value="${it.idx}" onchange="updateFabCount()">`:''}</td><td class="hw-name" data-label="作业">${esc(r.name)} <span class="tag ${cat==='other'?'':'hi'}" title="作业分类">${tpCategoryLabel(cat)}</span>${r.platform==='chaoxing'&&!isHwSelectable(r)?' <a href="https://i.chaoxing.com/" target="_blank" rel="noopener noreferrer">前往学习通手动作答</a>':r.platform==='icve'?' <span class="small muted">仅查看</span>':''}</td><td data-label="平台"><span class="tag">${esc(r.platform_name||platLabel(r.platform))}</span></td><td data-label="状态"><span class="tag ${r.state&&r.state.includes('未')?'warn':'ok'}">${esc(r.state)}</span></td></tr>`;}).join('')}
  </tbody></table>`;
  // 每项带 HW_ROWS 中的索引，避免全部账号下不同账号同 key 串位。
  const indexed=rows.map(r=>({r,idx:HW_ROWS.indexOf(r)}));
  // 课程分组默认收起，点击标题展开；展开状态记在内存，切页回来仍保持。
  if(!window._hwOpen) window._hwOpen={};
  const courseGroup=(gkey,course,items)=>{
    const open=!!window._hwOpen[gkey];
    return `<div style="margin:10px 0;border:1px solid var(--stroke);border-radius:10px;overflow:hidden">
      <div class="row spread" style="padding:10px 12px;cursor:pointer;background:var(--bg)" onclick="toggleHwGroup(${js(gkey)})">
        <span><b style="margin-right:6px">${open?'▾':'▸'}</b>${groupTitle(course,items)}</span>
        <span class="small muted">${items.length} 项 · ${open?'收起':'展开'}</span>
      </div>
      ${open?`<div style="padding:0 10px 10px">${hwTable(items)}</div>`:''}
    </div>`;
  };
  let body;
  if(allAccounts){
    const byAcc=Object.create(null);
    indexed.forEach(it=>{const k=it.r.account||'_';(byAcc[k]=byAcc[k]||{name:it.r.accountName||it.r.account||'未命名账号',courses:Object.create(null)});(byAcc[k].courses[it.r.course]=byAcc[k].courses[it.r.course]||[]).push(it);});
    body=Object.entries(byAcc).map(([slug,g])=>`<div class="card" style="margin-bottom:14px"><div class="row spread"><b>👤 ${esc(g.name)}</b><span class="small muted">${indexed.filter(it=>(it.r.account||'_')===slug).length} 项</span></div>
      ${Object.entries(g.courses).map(([course,items])=>courseGroup(slug+'|'+course,course,items)).join('')}</div>`).join('');
  } else {
    const groups=Object.create(null);
    indexed.forEach(it=>{(groups[it.r.course]=groups[it.r.course]||[]).push(it);});
    body=Object.entries(groups).map(([course,items])=>courseGroup('course|'+course,course,items)).join('');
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
let TASK_SELECTED=new Set();
let TASK_TAB='all';
let TASK_LOADING=false;
const TASK_TABS=[
  {key:'all',label:'全部'},
  {key:'running',label:'运行中'},
  {key:'queued',label:'排队中'},
  {key:'done',label:'已完成'},
  {key:'failed',label:'失败'},
  {key:'cancelled',label:'已取消'},
];
const TASK_STATUS_META={
  running:{label:'运行中',cls:'running'},
  queued:{label:'排队中',cls:'queued'},
  done:{label:'已完成',cls:'done'},
  failed:{label:'失败',cls:'failed'},
  cancelled:{label:'已取消',cls:'cancelled'},
};
const TASK_ACTION_LABEL={brush:'刷课',doHomework:'作业',redoHomework:'重做作业',doTaskPointHomework:'任务点作业'};
const TASK_PLATFORM_LABEL={zhs:'智慧树/知到',icve:'智慧职教',chaoxing:'学习通'};
function taskStatusInfo(status){
  const s=String(status||'');
  return TASK_STATUS_META[s]||{label:s||'未知',cls:'unknown'};
}
function taskTabMatch(t,tab){
  const s=t.status;
  if(tab==='all') return true;
  return s===tab;
}
function taskStatusRank(t){
  return ({running:0,queued:1,done:2,failed:3,cancelled:4})[t.status]??5;
}
function taskAccountLabel(slug){
  const s=String(slug||'');
  if(!s) return '当前账号';
  const a=(ACCOUNTS||[]).find(x=>x.slug===s);
  return a&&a.name?a.name:s;
}
function taskTimeLabel(ts){
  if(!ts) return '';
  const d=new Date(Number(ts));
  if(isNaN(d.getTime())) return '';
  const pad=n=>String(n).padStart(2,'0');
  const now=new Date();
  const hm=`${pad(d.getHours())}:${pad(d.getMinutes())}`;
  if(d.toDateString()===now.toDateString()) return `今天 ${hm}`;
  return `${pad(d.getMonth()+1)}-${pad(d.getDate())} ${hm}`;
}
function taskCardSignature(t){
  const p=t.payload||{};
  return [t.status,t.progress,t.name,t.message,t.type,t.action,t.account,p.platform,Number(t.logCount)||0].join('\u0001');
}
function taskCardHTML(t){
  const tid=String(t.id||'');
  const st=String(t.status||'');
  const meta=taskStatusInfo(st);
  const active=st==='queued'||st==='running';
  const pct=Math.max(0,Math.min(100,Math.round(Number(t.progress)||0)));
  const payload=t.payload||{};
  const plat=String(payload.platform||'');
  const platText=TASK_PLATFORM_LABEL[plat]||plat;
  const typeKey=String(t.type||t.action||'');
  const typeText=TASK_ACTION_LABEL[typeKey]||typeKey||'任务';
  const typeIcon=typeKey==='doHomework'||typeKey==='redoHomework'||typeKey==='doTaskPointHomework'?'📝':'📚';
  const fallbackMsg={running:'正在执行任务…',queued:'等待空闲通道调度',done:'任务已完成',failed:'任务执行失败，请查看日志',cancelled:'任务已取消'}[st]||'';
  const msg=String(t.message||'')||fallbackMsg;
  const acc=taskAccountLabel(t.account);
  const when=taskTimeLabel(t.created);
  const pick=active?`<label class="task-pick" title="勾选后可批量取消"><input type="checkbox" class="tck" aria-label="选择任务" value="${esc(tid)}" ${TASK_SELECTED.has(tid)?'checked':''} onchange="toggleTaskSelected(this.value,this.checked)"></label>`:`<span class="task-pick task-pick-off" aria-hidden="true"></span>`;
  return `${pick}
    <div class="task-main">
      <div class="task-card-head">
        <div class="task-title-wrap">
          <div class="task-title" title="${esc(t.name||'')}">${esc(t.name||'未命名任务')}</div>
          <div class="task-meta">
            <span class="task-chip" title="任务类型">${typeIcon} ${esc(typeText)}</span>
            ${platText?`<span class="task-chip" title="平台">🌐 ${esc(platText)}</span>`:''}
            <span class="task-chip" title="账号：${esc(t.account||'')}">👤 ${esc(acc)}</span>
            ${when?`<span class="task-chip task-time" title="创建时间">🕒 ${esc(when)}</span>`:''}
          </div>
        </div>
        <span class="task-status s-${meta.cls}"><i></i>${esc(meta.label)}</span>
      </div>
      <div class="task-progress">
        <div class="task-progress-head"><span class="small muted">当前进度</span><b>${pct}%</b></div>
        <div class="bar task-bar"><i style="width:${pct}%"></i></div>
      </div>
      <div class="task-message" title="${esc(msg)}">${esc(msg)}</div>
      <div class="task-foot">
        <span class="task-id" title="任务 ID：${esc(tid)}">${esc(tid)}</span>
        <div class="task-foot-actions">
          <button class="btn sm task-log-btn" onclick="showTaskLogs(${js(t.id)})" title="查看该任务的详细执行日志">📋 详细日志${Number(t.logCount)>0?` · ${Number(t.logCount)}`:''}</button>
          ${active?`<button class="btn sm danger task-cancel-btn" onclick="cancelTask(${js(t.id)})">取消任务</button>`:`<button class="btn sm danger task-del-btn" onclick="deleteTaskRecord(${js(t.id)})" title="删除单个任务记录及其详细日志">🗑 删除</button>`}
        </div>
      </div>
    </div>`;
}
async function pageTasks(){
  TASK_SELECTED=new Set();
  TASK_TAB='all';
  const tabs=TASK_TABS.map(x=>`<button class="task-tab${x.key===TASK_TAB?' active':''}" role="tab" aria-selected="${x.key===TASK_TAB}" data-ttab="${x.key}" onclick="setTaskTab('${x.key}')"><i class="task-tab-dot"></i><span>${esc(x.label)}</span><span class="task-tab-count" id="taskCount-${x.key}">0</span></button>`).join('');
  $('content').innerHTML=`<div class="card task-page">
    <div class="task-head">
      <div><h3>任务队列</h3><div class="small muted" id="tStats">正在读取队列…</div></div>
      <div class="task-head-actions">
        <label class="task-select-all small muted" title="只选择当前分类中可取消的排队/运行任务"><input type="checkbox" id="tAll" onchange="toggleAllTasks(this.checked)"><span>全选</span></label>
        <button class="btn sm danger" id="taskCancelSel" onclick="cancelSelectedTasks()" disabled>取消选中</button>
        <button class="btn sm danger" onclick="clearFinishedTasks()">清除已完成</button>
        <button class="btn sm" onclick="renderTasks()" title="立即刷新">↻ 刷新</button>
      </div>
    </div>
    <div class="task-tabs" id="taskTabs" role="tablist" aria-label="任务分类">${tabs}</div>
    <div id="tList" class="task-list"></div>
  </div>`;
  renderTasks();
  if(window._taskTimer) clearInterval(window._taskTimer);
  window._taskTimer=setInterval(()=>{ if(current==='tasks') renderTasks(); },1500);
}
function setTaskTab(tab){
  if(!TASK_TABS.some(x=>x.key===tab)) return;
  if(TASK_TAB===tab) return;
  TASK_TAB=tab;
  TASK_SELECTED.clear();
  document.querySelectorAll('#taskTabs .task-tab').forEach(btn=>{
    const on=btn.dataset.ttab===tab;
    btn.classList.toggle('active',on);
    btn.setAttribute('aria-selected',String(on));
  });
  const list=$('tList');
  if(list){ list.innerHTML=''; list.dataset.state=''; }
  renderTasks();
}
function updateTaskSelectionUI(){
  const n=TASK_SELECTED.size;
  const cancel=$('taskCancelSel');
  if(cancel){ cancel.disabled=n===0; cancel.textContent=n?`取消选中 (${n})`:'取消选中'; }
  const boxes=[...document.querySelectorAll('#taskGrid .tck:not(:disabled)')];
  const all=$('tAll');
  if(all){
    all.disabled=boxes.length===0;
    all.checked=boxes.length>0&&boxes.every(b=>b.checked);
    all.indeterminate=!all.checked&&boxes.some(b=>b.checked);
  }
}
async function renderTasks(){
  if(TASK_LOADING) return;
  TASK_LOADING=true;
  try{
    const d=await api('/api/tasks');
    if(current!=='tasks'||!$('tStats')||!$('tList')) return;
    if(d&&d.error) return;
    const rows=(d.items||[]).slice();
    // 分类互斥：每个任务只归入一个状态桶；全部 = 各状态桶之和（未知状态仅出现在全部）。
    const counts={all:rows.length,running:0,queued:0,done:0,failed:0,cancelled:0};
    rows.forEach(t=>{
      if(counts[t.status]!==undefined) counts[t.status]++;
    });
    TASK_TABS.forEach(x=>{ const el=$('taskCount-'+x.key); if(el) el.textContent=String(counts[x.key]||0); });
    const s=d.stats||{};
    const cxTasks=Number((d.platform_concurrency||{}).chaoxing||0);
    const scope=d.concurrency_scope==='per_account'?`账号间不限${cxTasks>1?` · 学习通同账号可并行 ${cxTasks} 门课`:''} · 其他单账号串行`:`并发 ${d.concurrency}`;
    $('tStats').textContent=`${scope} · 共 ${rows.length} 个任务 · 每 1.5 秒自动刷新`;
    rows.sort((a,b)=>taskStatusRank(a)-taskStatusRank(b) || (Number(b.created)||0)-(Number(a.created)||0) || String(b.id||'').localeCompare(String(a.id||'')));
    const visible=rows.filter(t=>taskTabMatch(t,TASK_TAB));
    const activeVisible=visible.filter(t=>t.status==='queued'||t.status==='running').map(t=>String(t.id||''));
    [...TASK_SELECTED].forEach(id=>{ if(!activeVisible.includes(id)) TASK_SELECTED.delete(id); });
    const list=$('tList');
    if(!visible.length){
      const emptyText={all:'还没有任务，去课程或作业页提交一个吧',running:'当前没有正在运行的任务',queued:'当前没有排队中的任务',failed:'没有失败的任务',done:'还没有已完成的任务',cancelled:'没有已取消的任务'}[TASK_TAB]||'当前分类暂无任务';
      list.dataset.state='empty';
      list.innerHTML=`<div class="task-empty"><div class="task-empty-icon">${TASK_TAB==='failed'?'✅':TASK_TAB==='all'?'📭':'🗂️'}</div><div>${esc(emptyText)}</div><div class="small muted">任务提交或状态变化后会自动显示在这里</div></div>`;
      updateTaskSelectionUI();
      return;
    }
    if(list.dataset.state!=='cards'||!$('taskGrid')){
      list.innerHTML='<div class="task-grid" id="taskGrid"></div>';
      list.dataset.state='cards';
    }
    const grid=$('taskGrid');
    const keep=new Set(visible.map(t=>String(t.id||'')));
    [...grid.children].forEach(ch=>{ if(!keep.has(ch.dataset.tid)) ch.remove(); });
    visible.forEach((t,i)=>{
      const tid=String(t.id||'');
      let card=grid.querySelector('[data-tid="'+CSS.escape(tid)+'"]');
      if(!card){ card=document.createElement('article'); card.dataset.tid=tid; card.className='task-card'; grid.appendChild(card); }
      const sig=taskCardSignature(t);
      if(card.dataset.sig!==sig){
        const meta=taskStatusInfo(t.status);
        card.className='task-card s-'+meta.cls;
        card.innerHTML=taskCardHTML(t);
        card.dataset.sig=sig;
      }
      if(grid.children[i]!==card) grid.insertBefore(card,grid.children[i]||null);
      const cb=card.querySelector('.tck'); if(cb) cb.checked=TASK_SELECTED.has(tid);
    });
    updateTaskSelectionUI();
  }finally{ TASK_LOADING=false; }
}
function toggleTaskSelected(id, checked){ if(checked) TASK_SELECTED.add(String(id)); else TASK_SELECTED.delete(String(id)); updateTaskSelectionUI(); }
function toggleAllTasks(checked){
  document.querySelectorAll('#taskGrid .tck:not(:disabled)').forEach(c=>{ if(checked) TASK_SELECTED.add(String(c.value)); else TASK_SELECTED.delete(String(c.value)); c.checked=checked; });
  updateTaskSelectionUI();
}
async function cancelTask(id){
  TASK_SELECTED.delete(String(id));
  const d=await post('/api/tasks/cancel',{id});
  toast(d.ok?'已取消任务':'取消失败：'+(d.error||d.message||''));
  renderTasks();
}
async function cancelSelectedTasks(){
  const ids=[...TASK_SELECTED];
  if(!ids.length){ toast('请先勾选要取消的任务'); return; }
  let ok=0;
  for(const id of ids){ const d=await post('/api/tasks/cancel',{id}); if(d.ok) ok++; }
  TASK_SELECTED.clear();
  toast(ok===ids.length?`已取消 ${ok} 个任务`:`已取消 ${ok}/${ids.length} 个任务`);
  renderTasks();
}
async function clearFinishedTasks(){
  if(!confirm('清除所有已完成/失败/已取消的任务记录？运行中和排队中的任务不受影响。')) return;
  const d=await post('/api/tasks/clear',{});
  toast('已清除 '+(d.count||0)+' 条'); renderTasks();
}
let _taskLogTimer=null,_taskLogId=null;
function escTaskLogLine(l){
  const lv=['info','ok','warn','err'].includes(l.level)?l.level:'info';
  const t=Number(l.time)||0; const d=new Date(t); const pad=(n,w=2)=>String(n).padStart(w,'0');
  const ts=isNaN(d.getTime())?'--:--:--':`${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(),3)}`;
  const pg=Number(l.progress);
  return `<div class="task-log-line lv-${lv}"><span class="tl-time">${esc(ts)}</span><span class="tl-level">${esc(lv.toUpperCase())}</span><span class="tl-msg">${esc(l.message||'')}</span>${Number.isFinite(pg)?`<span class="tl-prog">${esc(pg)}%</span>`:''}</div>`;
}
async function refreshTaskLogs(id){
  if(!_taskLogId||_taskLogId!==id)return;
  const d=await api('/api/tasks/logs?id='+encodeURIComponent(id));
  if(!_taskLogId||_taskLogId!==id)return;
  const box=$('taskLogList'), sum=$('taskLogSummary'), meta=$('taskLogMeta');
  if(!box)return;
  if(!d||d.ok===false||!d.task){ box.innerHTML='<div class="empty">任务不存在或已被删除</div>'; if(meta) meta.textContent=''; return; }
  const t=d.task, metaInfo=taskStatusInfo(t.status);
  const activeTask=t.status==='running'||t.status==='queued';
  const delBtn=$('taskLogDeleteBtn');
  if(delBtn){ delBtn.disabled=activeTask; delBtn.textContent=activeTask?'任务结束后可删除':'删除该任务记录'; delBtn.title=activeTask?'运行中/排队中请先取消任务再删除':''; }
  if(sum){
    const plat=TASK_PLATFORM_LABEL[String((t.payload||{}).platform||'')]||String((t.payload||{}).platform||'');
    const when=taskTimeLabel(t.created);
    sum.innerHTML=`<div class="task-log-title">${esc(t.name||'任务')}</div>
      <div class="row wrap task-log-meta"><span class="task-status s-${metaInfo.cls}"><i></i>${esc(metaInfo.label)}</span><span>${esc(taskAccountLabel(t.account))}</span>${plat?`<span>${esc(plat)}</span>`:''}${when?`<span>${esc(when)}</span>`:''}<span>进度 ${Math.max(0,Math.min(100,Math.round(Number(t.progress)||0)))}%</span></div>
      ${t.message?`<div class="task-log-current">当前：${esc(t.message)}</div>`:''}`;
  }
  const logs=Array.isArray(d.logs)?d.logs:[];
  if(meta) meta.textContent=`${logs.length} 条日志${t.status==='running'?' · 实时更新':''}`;
  if(!logs.length){ box.innerHTML='<div class="empty">暂无详细日志</div>'; return; }
  const nearBottom=box.scrollHeight-box.scrollTop-box.clientHeight<80;
  box.innerHTML=logs.map(escTaskLogLine).join('');
  if(nearBottom) box.scrollTop=box.scrollHeight;
}
async function showTaskLogs(id){
  closeTaskLog();
  _taskLogId=String(id||'');
  let m=document.getElementById('taskLogModal');
  if(!m){ m=document.createElement('div'); m.id='taskLogModal'; m.className='task-log-modal'; document.body.appendChild(m); }
  m.style.display='grid';
  m.innerHTML=`<div class="card task-log-dialog">
    <div class="task-log-head"><div><div class="eyebrow">TASK LOG</div><h3>任务详细日志</h3></div><button class="btn sm" onclick="closeTaskLog()">关闭</button></div>
    <div id="taskLogSummary"></div>
    <div class="task-log-toolbar"><span id="taskLogMeta" class="small muted">加载中…</span></div>
    <div id="taskLogList" class="task-log-list"><div class="empty">正在读取详细日志…</div></div>
    <div class="task-log-foot"><span class="small muted">日志按时间顺序记录课程/作业进度、题目作答与异常信息；运行中任务实时追加，完成后保留。</span><button class="btn sm danger" id="taskLogDeleteBtn" onclick="deleteTaskRecord(${js(_taskLogId)})">删除该任务记录</button></div>
  </div>`;
  await refreshTaskLogs(_taskLogId);
  if(_taskLogTimer) clearInterval(_taskLogTimer);
  _taskLogTimer=setInterval(()=>{ if(current==='tasks'&&_taskLogId&&document.getElementById('taskLogModal')) refreshTaskLogs(_taskLogId); }, 1000);
}
function closeTaskLog(){
  _taskLogId=null;
  if(_taskLogTimer){ clearInterval(_taskLogTimer); _taskLogTimer=null; }
  const m=document.getElementById('taskLogModal'); if(m) m.style.display='none';
}
async function deleteTaskRecord(id){
  if(!confirm('删除这个任务记录及其详细日志？此操作只影响队列池记录，不会撤销已完成的刷课/作业结果。')) return;
  const d=await post('/api/tasks/delete',{id});
  if(d&&d.ok){
    if(_taskLogId===String(id)) closeTaskLog();
    toast('已删除任务记录和详细日志');
    renderTasks();
  }else{
    toast('删除失败：'+((d&&(d.error||d.message))||''));
  }
}

/* ---------- 日志 ---------- */
async function pageLogs(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3>运行日志</h3><span class="spacer"></span><button class="btn sm" onclick="clearLogs()">清空</button><button class="btn sm" onclick="refresh()">↻</button></div><div class="logbox" id="logBox"></div></div>`;
  const d=await api('/api/logs'); const rows=d.logs||[];
  $('logBox').innerHTML=rows.length?rows.map(l=>`<div class="logline"><span class="t">${new Date(l.time).toLocaleTimeString()}</span><span class="lv lv-${esc(l.level)}">${esc(l.level.toUpperCase())}</span><span>${esc(l.message)}</span></div>`).join(''):'<div class="empty">暂无日志</div>';
}
async function clearLogs(){ await post('/api/logs/clear',{}); refresh(); }

/* ---------- 更新日志 ---------- */
async function pageChangelog(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3 style="margin:0">更新日志</h3><span class="spacer"></span><button class="btn sm" onclick="checkUpdate()">检查更新</button><button class="btn sm" onclick="pageChangelog()">↻ 刷新</button></div>
    <div id="chgList"><div class="empty">加载中…</div></div></div>`;
  const d=await api('/api/changelog');
  const items=(d&&d.items)||[];
  const el=$('chgList'); if(!el) return;
  if(!items.length){ el.innerHTML='<div class="empty">暂无更新记录</div>'; return; }
  el.innerHTML=`<div class="small muted" style="margin-bottom:6px">当前版本 v${esc((d&&d.current)||'')}</div>`+items.map(e=>`<div style="padding:10px 0;border-bottom:1px solid var(--stroke)">
    <div class="row" style="gap:8px;flex-wrap:wrap"><span class="tag hi">${esc(e.date||'')}</span><b>${esc(e.title||'')}</b></div>
    <ul style="margin:6px 0 0 20px;padding:0;line-height:1.75;font-size:13px">${(e.items||[]).map(x=>`<li>${esc(x)}</li>`).join('')}</ul>
  </div>`).join('');
}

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
  el.innerHTML=items.length?`<table class="proxyTable"><thead><tr><th>地址</th><th>状态</th><th>延迟</th><th>用量</th><th></th></tr></thead><tbody>`+
    items.map(p=>`<tr><td data-label="地址" class="proxy-address">${esc(p.address)}</td><td data-label="状态"><span class="tag ${p.alive?'ok':'err'}">${p.alive?'可用':'失效'}</span></td><td data-label="延迟">${p.latency_ms>=0?esc(p.latency_ms)+'ms':'—'}</td><td data-label="用量">${esc(p.use_count||0)}</td><td data-label="" class="row-act"><button class="btn sm danger" onclick="removeProxy(${js(p.address)})">删</button></td></tr>`).join('')+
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
  el.innerHTML=items.length?items.map(r=>`<div class="row spread wrap schedule-row" style="padding:8px 0;border-bottom:1px solid var(--stroke)">
    <div class="schedule-info"><b>${esc(r.name)}</b><div class="small muted">${esc(r.type)} · ${esc(r.expr)} · ${esc(r.action)}</div></div>
    <div class="row wrap schedule-actions" style="gap:6px"><span class="tag ${r.enabled?'ok':'warn'}">${r.enabled?'启用':'停用'}</span>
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
const TAG_META={'task-start':'任务开始','filter':'筛选','course-start':'课程开始','chapter':'章节','course-done':'课程完成','task-end':'任务结束','homework':'作业','brush':'刷课','login':'登录'};
const LEVEL_META={ok:'成功',info:'信息',warn:'警告',err:'错误'};
let ACT_ACC='',ACT_TAG='',ACT_PLAT='';
async function pageActivity(){
  $('content').innerHTML=`<div class="card"><div class="toolbar activity-toolbar" style="gap:8px"><h3 style="margin:0">任务动态</h3><span class="spacer"></span>
    <select id="actAcc" onchange="ACT_ACC=this.value;renderActivity()"><option value="">全部账号</option></select>
    <select id="actPlat" onchange="ACT_PLAT=this.value;renderActivity()">${platOptions()}</select>
    <select id="actTag" onchange="ACT_TAG=this.value;renderActivity()"><option value="">全部类型</option></select>
    <select id="actLevel" onchange="renderActivity()"><option value="">全部级别</option><option value="err">只看错误</option><option value="warn">只看警告</option><option value="ok">只看成功</option><option value="info">只看信息</option></select>
    <input id="actQ" placeholder="搜索内容" style="min-width:140px;padding:6px" oninput="renderActivity()">
    <button class="btn sm" onclick="renderActivity()">↻</button><button class="btn sm danger" onclick="clearActivity()">清除动态</button></div><div id="actList" style="margin-top:12px"></div></div>`;
  const [tags,accs]=await Promise.all([api('/api/logs/activity/tags'),api('/api/accounts')]);
  const ts=$('actTag'); if(ts) ts.innerHTML='<option value="">全部类型</option>'+(tags.tags||[]).map(t=>`<option value="${esc(t)}">${esc(TAG_META[t]||t)}</option>`).join('');
  const as=$('actAcc'); if(as) as.innerHTML='<option value="">全部账号</option>'+(accs.items||[]).map(a=>`<option value="${esc(a.slug)}">${esc(a.name)}</option>`).join('');
  renderActivity();
  if(window._actTimer) clearInterval(window._actTimer);
  window._actTimer=setInterval(()=>{ if(current==='activity') renderActivity(); },3000);
}
async function renderActivity(){
  let u='/api/logs/activity?limit=300';
  if(ACT_ACC) u+='&account='+encodeURIComponent(ACT_ACC);
  if(ACT_PLAT) u+='&platform='+encodeURIComponent(ACT_PLAT);
  if(ACT_TAG) u+='&tag='+encodeURIComponent(ACT_TAG);
  const d=await api(u); let rows=d.items||[]; const el=$('actList'); if(!el) return;
  const lv=($('actLevel')||{}).value||'', q=(($('actQ')||{}).value||'').toLowerCase();
  if(lv) rows=rows.filter(r=>r.level===lv);
  if(q) rows=rows.filter(r=>String(r.message||'').toLowerCase().includes(q)||String(r.account||'').toLowerCase().includes(q));
  const lvTag=v=>`<span class="tag ${v==='ok'?'ok':v==='warn'?'warn':v==='err'?'err':''}">${esc(LEVEL_META[v]||v||'')}</span>`;
  el.innerHTML=rows.length?rows.map(r=>`<div style="padding:9px 0;border-bottom:1px solid var(--stroke)">
    <div class="row" style="gap:8px;flex-wrap:wrap">${lvTag(r.level)}<span class="tag">${esc(TAG_META[r.tag]||r.tag||'')}</span><span>${esc(r.message)}</span>${/滑块|验证码/.test(r.message||'')?`<button class="btn sm" onclick="go('captchas')">去验证</button>`:''}</div>
    <div class="small muted" style="margin-top:3px">${esc(r.account||'')} ${esc(r.platform?platLabel(r.platform):'')} · ${new Date(r.time).toLocaleString()}</div></div>`).join(''):'<div class="empty">暂无动态，刷课/做作业后会记录</div>';
}
async function clearActivity(){
  if(!confirm('清除所有任务动态记录？（不影响账号、题库等数据）')) return;
  await post('/api/logs/clear',{scope:'activity'});
  toast('已清除任务动态'); renderActivity();
}

/* ---------- 验证码：只显示验证码弹窗，用户点选后继续任务 ---------- */
let CAP_ITEMS=[];
let CAP_SESSION={}; // 验证码 id → 浏览器会话状态（由后端 /api/captcha/browser/* 提供）
let CAP_POLL={};    // 验证码 id → 轮询定时器（starting 状态下自动刷新）
let _capSig='';     // 待处理验证码签名（全局轮询对比，变化时自动刷新验证码页）

/* ---------- 学习通签到 ---------- */
const SIGNIN={items:[],warnings:[],cache:[],busy:false,stream:null,scanTimer:null,contScanning:false,offerBusy:false,scanLastText:'',scanLastAt:0,loadedKey:'',watchInitialized:false,watchLastCache:''};

function validSigninAccounts(){ return ACCOUNTS.filter(a=>a.chaoxing==='VALID'); }

function signinAccLabel(a){
  const nm=(a&&a.name)||(a&&a.slug)||'';
  const slug=(a&&a.slug)||'';
  return nm&&nm!==slug?nm+' ('+slug+')':slug||nm;
}

async function pageSignin(){
  await loadAccounts();
  const valid=validSigninAccounts();
  const invalid=ACCOUNTS.filter(a=>a.chaoxing!=='VALID');
  $('content').innerHTML=`
    <div class="card" style="margin-bottom:16px;border-left:3px solid var(--hi)">
      <div class="row spread wrap" style="gap:8px;align-items:center">
        <div><b style="font-size:15px">✅ 有效学习通账号（可多选）</b><div class="small muted" style="margin-top:3px">只列出学习通登录态 <code>VALID</code> 的账号；勾选顺序就是签到排队顺序。扫描活动、手动提交、持续扫码都作用于这里勾选的账号。</div></div>
        <div class="row wrap" style="gap:6px">
          <button class="btn sm" onclick="setSignWatchAccounts(true)">全选有效</button>
          <button class="btn sm" onclick="setSignWatchAccounts(false)">清空</button>
          <button class="btn sm" onclick="refreshSigninAccounts()">↻ 检测登录态</button>
          <button class="btn sm primary" onclick="loadSigninActivities()">↻ 扫描所选账号签到</button>
        </div>
      </div>
      <div id="sigValidAccounts" class="row wrap" style="gap:6px 8px;margin-top:10px">
        ${valid.length?valid.map(a=>`<label class="tag" style="display:inline-flex;align-items:center;gap:5px;cursor:pointer;padding:5px 10px;font-weight:500"><input type="checkbox" class="sig-watch-acc" value="${esc(a.slug)}" checked style="width:14px!important;height:14px!important;padding:0!important;margin:0;accent-color:var(--hi)">${esc(signinAccLabel(a))}</label>`).join(''):'<span class="tag err">没有学习通登录态有效的账号，请先到「平台登录」完成学习通登录</span>'}
      </div>
      ${invalid.length?`<div class="small muted" style="margin-top:8px">已隐藏 ${invalid.length} 个登录态无效/未登录账号：${esc(invalid.map(a=>a.name||a.slug).join('、'))}</div>`:''}
      <div class="row wrap" style="margin-top:8px"><span id="sigScanStatus" class="small muted"></span></div>
    </div>
    <div class="card" style="margin-bottom:16px;border-left:3px solid var(--ok)">
      <div class="row spread wrap" style="gap:8px;align-items:center">
        <div><b style="font-size:16px">📹 持续扫码 · 一人扫码，多账号签到</b><div class="small muted" style="margin-top:3px">镜头持续识别老师二维码；每次识别到新码自动写入项目本地缓存 <code>web-data/sign-qr-cache.json</code>，并按勾选账号顺序排队模拟扫码。无需截图文件夹。</div></div>
        <span id="sigContTag" class="tag">未开启</span>
      </div>
      <div class="small muted" style="margin-top:10px">👥 目标账号使用本页顶部勾选的有效学习通账号（按勾选顺序逐个排队）；修改勾选后立即对下一次扫码生效。</div>
      <div class="grid g2" style="margin-top:12px;align-items:start">
        <div>
          <div class="row wrap" style="gap:8px;align-items:center">
            <button class="btn primary" id="sigContStart" onclick="startContinuousScan()">▶ 开启持续扫码</button>
            <button class="btn danger" onclick="stopContinuousScan()">■ 停止扫码</button>
          </div>
          <div class="small muted" style="margin-top:8px">镜头保持开启；扫到新码自动保存缓存并排队，不会停止。同一个二维码 2.5 秒内不重复入队；老师换码后自动按新码再次排队。账号之间严格串行。</div>
          <div id="sigContMeta" class="small muted" style="margin-top:8px">尚未开启持续扫码</div>
        </div>
        <div id="sigCamBox" style="display:none">
          <video id="sigCam" playsinline muted style="width:100%;max-height:300px;border-radius:12px;background:#000;object-fit:cover"></video>
          <div class="row spread" style="margin-top:6px"><span class="small muted">持续识别中，可直接对准下一张新码…</span><button class="btn sm" onclick="stopContinuousScan()">停止扫码</button></div>
        </div>
      </div>
      <div id="sigQueueMeta" class="small muted" style="margin-top:10px">正在读取队列状态…</div>
      <div id="sigWatchEvents" style="margin-top:8px"></div>
    </div>
    <div class="grid g2">
      <div class="card">
        <h3>📷 二维码签到 / 手动上传提交</h3>
        <p class="desc">支持完整 <code>SIGNIN:...</code> 二维码原串、含 activeId/enc 的链接，或直接填写 enc；提交后保存到项目缓存并给顶部勾选的多个账号排队。</p>
        <textarea id="sigQrInput" placeholder="示例：SIGNIN:activeId=269000001&uid=...&enc=...-2&#10;也可以粘贴 https://...?...&enc=... 或 enc=..." style="min-height:100px"></textarea>
        <div class="row wrap" style="gap:8px;margin-top:10px">
          <button class="btn primary" id="sigSubmitBtn" onclick="submitSigninQR()">🚀 提交给勾选账号排队</button>
          <label class="btn" style="margin:0;display:inline-flex;align-items:center">🖼 上传二维码图片<input type="file" id="sigFile" accept="image/*" onchange="scanSignImage(event)" style="display:none"></label>
          <button class="btn" onclick="previewSignQR()">▦ 解析 / 生成二维码</button>
          <button class="btn" onclick="clearSignForm()">清空</button>
        </div>
        <div class="row wrap" style="gap:8px;margin-top:12px">
          <input id="sigActiveId" placeholder="可选 activeId" style="min-width:170px">
          <input id="sigEnc" placeholder="可选 enc（若上方未包含）" style="min-width:190px">
          <input id="sigCode" placeholder="可选 code（动态二维码）" style="min-width:170px">
          <input id="sigCourseId" placeholder="可选 courseId" style="min-width:140px">
        </div>
        <div id="sigParseBox" style="margin-top:12px"></div>
        <div id="sigQrPreview" style="margin-top:12px"></div>
        <div id="sigResult" style="margin-top:12px"></div>
        <div style="margin-top:16px;border-top:1px solid var(--stroke);padding-top:12px">
          <div class="row spread wrap" style="gap:8px;align-items:center">
            <b>本地扫码缓存</b>
            <div class="row" style="gap:6px"><button class="btn sm" onclick="loadSigninCache()">↻ 刷新</button><button class="btn sm danger" onclick="clearSigninCache()">清空缓存</button></div>
          </div>
          <div class="small muted" style="margin-top:4px">上传图片 / 摄像头 / 粘贴解析出的 enc、动态 code 与原二维码内容自动保存在项目本地缓存。可在顶部改选多个有效账号后直接用同一缓存排队签到，enc 有效期由学习通平台校验。</div>
          <div id="sigCache" style="margin-top:10px"><div class="small muted">正在读取本地缓存…</div></div>
        </div>
      </div>
      <div class="card">
        <h3>进行中的签到活动</h3>
        <p class="desc">仅显示 status=1 的进行中活动；已签到状态来自平台 getAttendInfo。当前版本先支持二维码签到。</p>
        <div id="sigActs"><div class="small muted">点击「扫描进行中签到」检测…</div></div>
      </div>
    </div>`;
  SIGNIN.loadedKey='';
  SIGNIN.watchInitialized=true;
  loadSigninActivities();
  loadSigninCache();
  loadSigninQueueStatus(false);
  if(window._signWatchTimer) clearInterval(window._signWatchTimer);
  window._signWatchTimer=setInterval(()=>{ if(current==='signin') loadSigninQueueStatus(true); },1500);
}

async function refreshSigninAccounts(){
  toast('正在检测各账号学习通登录态…');
  await api('/api/accounts/verify');
  await loadAccounts();
  if(current==='signin'){ await pageSignin(); toast('登录态检测完成，只保留有效账号'); }
}

async function loadSigninActivities(){
  const st=$('sigScanStatus');
  const selected=signWatchSelectedAccounts();
  if(!selected.length){
    SIGNIN.items=[]; SIGNIN.warnings=[];
    if(st) st.textContent='请先勾选至少一个有效学习通账号';
    renderSigninActivities();
    return;
  }
  const items=[]; const warnings=[];
  for(let i=0;i<selected.length;i++){
    const slug=selected[i];
    const acc=ACCOUNTS.find(a=>a.slug===slug)||{slug:slug,name:slug};
    if(st) st.textContent=`正在扫描有效学习通账号 ${i+1}/${selected.length}：${acc.name||slug}…`;
    const d=await api('/api/sign/activities?account='+encodeURIComponent(slug));
    if(current!=='signin') return;
    if(!d||d.ok===false){
      warnings.push((acc.name||slug)+'：'+((d&&(d.message||d.error))||'扫描失败'));
      continue;
    }
    const accName=acc.name||slug;
    (d.items||[]).forEach(it=>items.push(Object.assign({},it,{account:slug,accountName:accName})));
    (d.warnings||[]).forEach(w=>warnings.push(accName+' / '+w));
  }
  SIGNIN.items=items; SIGNIN.warnings=warnings;
  if(st) st.textContent=`已扫描 ${selected.length} 个有效账号 · 发现 ${items.length} 个进行中签到`+(warnings.length?` · ${warnings.length} 条提示`:'');
  renderSigninActivities();
}

function renderSigninActivities(){
  const box=$('sigActs'); if(!box) return;
  const items=SIGNIN.items||[];
  let html='';
  if(!items.length){
    html='<div class="small muted">没有发现进行中的学习通签到活动。请确认老师已发起签到，或重新扫描。</div>';
  }else{
    html=items.map(a=>{
      const qr=Number(a.otherId)===2;
      const signed=!!a.signed;
      const attend=Number(a.attendStatus||0);
      const pending=!signed&&attend===0;
      const stateText=signed?('✓ '+(a.attendText||'已签到')):(a.attendText||'待签到');
      const when=a.startTime?' · '+new Date(Number(a.startTime)).toLocaleString():'';
      return `<div class="card" style="padding:14px;margin-bottom:10px;border-left:3px solid ${qr?'var(--hi)':'var(--stroke)'}">
        <div class="row spread wrap" style="gap:8px"><b>${esc(a.name||'签到活动')}</b><span class="row" style="gap:5px"><span class="tag ok">${esc(a.accountName||a.account||'')}</span><span class="tag ${qr?'hi':''}">${esc(a.typeName||('类型 '+a.otherId))}</span></span></div>
        <div class="small muted" style="margin-top:5px">${esc(a.courseName||'')} · activeId ${esc(a.id)}${esc(when)}</div>
        <div class="row wrap" style="gap:8px;margin-top:10px">
          <span class="tag ${signed?'ok':(pending?'warn':'')}">${esc(stateText)}</span>
          ${qr&&pending?`<button class="btn sm primary" onclick="pickSigninActivity(${js(a.id)},${js(a.courseId||'')})">选择此二维码签到</button>`:(qr?'<span class="small muted">当前状态不可提交</span>':'<span class="small muted">当前版本先支持二维码签到</span>')}
        </div></div>`;
    }).join('');
  }
  if(SIGNIN.warnings&&SIGNIN.warnings.length){
    html+=`<div class="small muted" style="margin-top:8px">扫描提示：${esc(SIGNIN.warnings.slice(0,4).join('；'))}${SIGNIN.warnings.length>4?'…':''}</div>`;
  }
  box.innerHTML=html;
}

function pickSigninActivity(id,courseId){
  if($('sigActiveId')) $('sigActiveId').value=id||'';
  if($('sigCourseId')) $('sigCourseId').value=courseId||'';
  toast('已选择活动 '+(id||''));
  const el=$('sigEnc'); if(el&&!el.value) el.focus();
}

function signinReqFromForm(source){
  return {
    source:source||'paste',
    content:(($('sigQrInput')||{}).value||'').trim(),
    activeId:(($('sigActiveId')||{}).value||'').trim(),
    enc:(($('sigEnc')||{}).value||'').trim(),
    code:(($('sigCode')||{}).value||'').trim(),
    courseId:(($('sigCourseId')||{}).value||'').trim(),
  };
}

function clearSignForm(){
  stopSignCamera();
  ['sigQrInput','sigActiveId','sigEnc','sigCode','sigCourseId'].forEach(id=>{ const el=$(id); if(el) el.value=''; });
  ['sigParseBox','sigQrPreview','sigResult'].forEach(id=>{ const el=$(id); if(el) el.innerHTML=''; });
  const f=$('sigFile'); if(f) f.value='';
}

function renderSignQR(box,text){
  if(!box) return;
  if(!window.QR||typeof window.QR.encode!=='function'){
    box.innerHTML='<span class="small muted">二维码编码库未加载</span>';
    return;
  }
  try{
    const qr=window.QR.encode(text,'M');
    const quiet=4, scale=Math.max(4,Math.floor(320/(qr.size+quiet*2)));
    const w=(qr.size+quiet*2)*scale;
    const cv=document.createElement('canvas'); cv.width=w; cv.height=w;
    const ctx=cv.getContext('2d'); ctx.fillStyle='#fff'; ctx.fillRect(0,0,w,w); ctx.fillStyle='#000';
    for(let y=0;y<qr.size;y++) for(let x=0;x<qr.size;x++) if(qr.modules[y][x]) ctx.fillRect((x+quiet)*scale,(y+quiet)*scale,scale,scale);
    cv.style.width='min(240px,100%)'; cv.style.height='auto'; cv.style.borderRadius='10px'; cv.style.border='1px solid var(--stroke)'; cv.style.background='#fff';
    const wrap=document.createElement('div'); wrap.style.cssText='display:flex;gap:14px;align-items:flex-start;flex-wrap:wrap';
    wrap.appendChild(cv);
    const side=document.createElement('div'); side.style.cssText='flex:1;min-width:160px';
    const cap=document.createElement('div'); cap.className='small muted'; cap.textContent='二维码预览（版本 '+qr.version+'，内容来自输入；手工 enc 会生成规范 SIGNIN 格式）';
    const dl=document.createElement('a'); dl.className='btn sm'; dl.style.cssText='display:inline-block;margin-top:8px;text-decoration:none'; dl.href=cv.toDataURL('image/png'); dl.download='chaoxing-signin-qr.png'; dl.textContent='下载二维码 PNG';
    side.appendChild(cap); side.appendChild(dl); wrap.appendChild(side);
    box.innerHTML=''; box.appendChild(wrap);
  }catch(e){
    box.innerHTML=`<span class="small muted">二维码预览生成失败：${esc(e.message||e)}</span>`;
  }
}

async function previewSignQR(source='paste'){
  const req=signinReqFromForm(source);
  if(!req.content&&!req.enc&&!req.code&&!req.activeId){ toast('请先粘贴二维码内容或填写 enc/activeId/code'); return false; }
  const d=await post('/api/sign/qr/parse',req);
  if(current!=='signin') return false;
  const pbox=$('sigParseBox'), qbox=$('sigQrPreview');
  if(!d||!d.ok){
    if(pbox) pbox.innerHTML=`<div class="tag err">解析失败</div> <span class="small muted">${esc((d&&(d.message||d.error))||'')}</span>`;
    if(qbox) qbox.innerHTML='';
    return false;
  }
  if($('sigActiveId')&&d.activeId) $('sigActiveId').value=d.activeId;
  if($('sigEnc')&&d.enc) $('sigEnc').value=d.enc;
  if($('sigCode')&&d.code) $('sigCode').value=d.code;
  if($('sigCourseId')&&d.courseId) $('sigCourseId').value=d.courseId;
  if(pbox) pbox.innerHTML=`<div class="row wrap" style="gap:8px;align-items:center"><span class="tag ok">解析成功</span>
    <span class="small muted">来源：${esc(d.source||'')} · activeId：${esc(d.activeId||'自动匹配')} · enc：${esc(d.enc||'')}${d.code?' · code：'+esc(d.code):''}</span></div>
    <div class="small muted" style="margin-top:4px;word-break:break-all">规范内容：<code>${esc(d.canonical||'')}</code></div>`;
  renderSignQR(qbox,d.content||d.canonical||req.content);
  loadSigninCache();
  return true;
}

async function submitSigninQR(override){
  if(SIGNIN.busy) return;
  const accounts=signWatchSelectedAccounts();
  if(!accounts.length){ toast('请先在上方勾选至少一个有效学习通账号'); return; }
  const req=(override&&override.cacheId)
    ? {cacheId:override.cacheId,accounts:accounts,source:'cache'}
    : Object.assign(signinReqFromForm('manual'),{accounts:accounts});
  if(!req.cacheId&&!req.content&&!req.enc&&!req.code&&!req.activeId){
    toast('请先扫描/粘贴二维码内容或填写 enc/code');
    return;
  }
  const btn=$('sigSubmitBtn'); if(btn) btn.disabled=true;
  SIGNIN.busy=true;
  const box=$('sigResult'); if(box) box.innerHTML='<div class="small muted">正在解析二维码、保存项目本地缓存并给所选账号排队…</div>';
  const d=await post('/api/sign/qr/offer',req);
  SIGNIN.busy=false;
  if(btn) btn.disabled=false;
  loadSigninCache();
  loadSigninQueueStatus(true);
  if(current!=='signin') return;
  const out=$('sigResult'); if(!out) return;
  if(d&&d.ok){
    out.innerHTML=`<div class="card" style="padding:12px;border-left:3px solid var(--ok)">
      <div class="row wrap" style="gap:8px;align-items:center"><span class="tag ok">✅ 已加入签到队列</span><span class="small muted">${esc(d.queued||accounts.length)} 个账号依次模拟扫码</span></div>
      <div style="margin-top:6px;font-weight:600">${esc(d.message||'二维码已保存到项目本地缓存')}</div>
      <div class="small muted" style="margin-top:5px;word-break:break-all">缓存 ${esc(d.cacheId||'')} · activeId ${esc(d.activeId||'自动匹配')} · enc ${esc(d.enc||'')}${d.code?' · code '+esc(d.code):''}</div>
      <div class="small muted" style="margin-top:5px">账号：${esc((d.accounts||accounts).join(' → '))} · 执行结果见「自动签到事件」</div></div>`;
    toast('已加入队列：'+(d.queued||accounts.length)+' 个账号');
  }else{
    const msg=(d&&(d.message||d.error))||'未知错误';
    out.innerHTML=`<div class="card" style="padding:12px;border-left:3px solid var(--err)">
      <div class="row wrap" style="gap:8px;align-items:center"><span class="tag err">提交未成功</span><span class="small muted">${esc((d&&(d.error||''))||'')}</span></div>
      <div style="margin-top:6px;word-break:break-word">${esc(msg)}</div></div>`;
    toast('提交未成功：'+String(msg).slice(0,60));
  }
}

function signWatchSelectedAccounts(){
  return Array.from(document.querySelectorAll('.sig-watch-acc:checked')).map(x=>x.value);
}

function setSignWatchAccounts(all){
  document.querySelectorAll('.sig-watch-acc').forEach(b=>{ b.checked=!!all; });
}

async function startContinuousScan(){
  const accounts=signWatchSelectedAccounts();
  if(!accounts.length){ toast('请先勾选至少一个自动签到账号'); return; }
  if(!navigator.mediaDevices||!navigator.mediaDevices.getUserMedia){
    toast('当前浏览器/地址不支持摄像头，请用上传二维码图片或粘贴内容');
    return;
  }
  stopSignCamera();
  let stream;
  try{
    stream=await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:'environment'}},audio:false});
  }catch(e){
    toast('无法打开摄像头：'+(e.message||e));
    return;
  }
  const box=$('sigCamBox'), v=$('sigCam');
  if(!box||!v){ stream.getTracks().forEach(t=>t.stop()); return; }
  stopSignCamera();
  v.srcObject=stream; box.style.display='';
  SIGNIN.stream=stream;
  SIGNIN.contScanning=true; SIGNIN.offerBusy=false; SIGNIN.scanLastText=''; SIGNIN.scanLastAt=0;
  const tag=$('sigContTag'); if(tag){ tag.textContent='持续扫码中'; tag.className='tag ok'; }
  const btn=$('sigContStart'); if(btn) btn.disabled=true;
  const meta=$('sigContMeta'); if(meta) meta.textContent='摄像头已开启 · 目标账号 '+accounts.length+' 个 · 对准教师二维码即可';
  try{ v.play().catch(()=>{}); }catch(e){}
  const cv=document.createElement('canvas');
  const ctx=cv.getContext('2d',{willReadFrequently:true});
  const tick=()=>{
    if(!SIGNIN.contScanning||!SIGNIN.stream||current!=='signin') return;
    if(v.readyState>=2&&v.videoWidth&&!SIGNIN.offerBusy){
      const maxSide=900, scale=Math.min(1,maxSide/Math.max(v.videoWidth,v.videoHeight));
      cv.width=Math.max(1,Math.round(v.videoWidth*scale)); cv.height=Math.max(1,Math.round(v.videoHeight*scale));
      if(cv.width>0&&cv.height>0){
        ctx.drawImage(v,0,0,cv.width,cv.height);
        let code='';
        try{
          const img=ctx.getImageData(0,0,cv.width,cv.height);
          if(window.jsQR){
            const r=window.jsQR(img.data,img.width,img.height,{inversionAttempts:'attemptBoth'});
            if(r&&r.data) code=String(r.data).trim();
          }
        }catch(e){}
        if(code){
          const now=Date.now();
          if(code!==SIGNIN.scanLastText||now-SIGNIN.scanLastAt>2500){
            const currentAccounts=signWatchSelectedAccounts();
            if(currentAccounts.length){
              SIGNIN.scanLastText=code; SIGNIN.scanLastAt=now;
              offerScannedQR(code,currentAccounts);
            }else{
              const meta=$('sigContMeta'); if(meta) meta.textContent='识别到二维码，但顶部没有勾选有效账号，请勾选后再扫…';
            }
          }
        }
      }
    }
    SIGNIN.scanTimer=setTimeout(tick,120);
  };
  tick();
}

async function offerScannedQR(code,accounts){
  SIGNIN.offerBusy=true;
  const meta=$('sigContMeta');
  if(meta) meta.textContent='识别到二维码，正在写入项目本地缓存并排队…';
  try{
    const d=await post('/api/sign/qr/offer',{content:code,accounts:accounts,source:'camera'});
    if(!SIGNIN.contScanning||current!=='signin') return;
    if(d&&d.ok){
      const ta=$('sigQrInput'); if(ta) ta.value=code;
      if(meta) meta.textContent=`✅ 已保存本地缓存 · activeId ${d.activeId||'自动匹配'} · ${d.queued||0} 个账号已排队 · 继续扫描下一张`;
      toast('已入队 '+(d.queued||0)+' 个账号，请继续扫码');
      loadSigninCache(); loadSigninQueueStatus(true);
    }else if(meta){
      meta.textContent='识别到的不是有效学习通签到码：'+((d&&(d.message||d.error))||'')+'，继续扫描…';
    }
  }finally{
    SIGNIN.offerBusy=false;
  }
}

function stopSignCamera(){
  if(SIGNIN.scanTimer){ clearTimeout(SIGNIN.scanTimer); SIGNIN.scanTimer=null; }
  if(SIGNIN.stream){ try{ SIGNIN.stream.getTracks().forEach(t=>t.stop()); }catch(e){} SIGNIN.stream=null; }
  const v=$('sigCam'); if(v){ try{ v.pause(); }catch(e){} v.srcObject=null; }
  const box=$('sigCamBox'); if(box) box.style.display='none';
  const was=SIGNIN.contScanning;
  SIGNIN.contScanning=false; SIGNIN.offerBusy=false;
  const tag=$('sigContTag'); if(tag){ tag.textContent='未开启'; tag.className='tag'; }
  const btn=$('sigContStart'); if(btn) btn.disabled=false;
  const meta=$('sigContMeta'); if(meta&&was) meta.textContent='持续扫码已停止（已排队的账号仍会继续完成）';
}

function stopContinuousScan(){ stopSignCamera(); toast('已停止持续扫码'); }

async function signImageSource(file){
  if(typeof createImageBitmap==='function'){
    const bmp=await createImageBitmap(file);
    return {src:bmp,w:bmp.width,h:bmp.height,close:function(){ try{ bmp.close(); }catch(e){} }};
  }
  const url=URL.createObjectURL(file);
  try{
    const img=new Image(); img.src=url; await img.decode();
    return {src:img,w:img.naturalWidth,h:img.naturalHeight,close:function(){ URL.revokeObjectURL(url); }};
  }catch(e){ URL.revokeObjectURL(url); throw e; }
}

// 任意尺寸/方向/截图的二维码：先试原生 BarcodeDetector，再用 jsQR 多尺度+四个方向+反色回退。
function decodeSignQRWithJSQR(src,w,h){
  if(!window.jsQR) return '';
  const scales=[2000,1200,700];
  const rotations=[0,90,180,270];
  const seen=new Set();
  for(const maxSide of scales){
    const scale=Math.min(1,maxSide/Math.max(w,h));
    const key=Math.round(w*scale)+'x'+Math.round(h*scale);
    if(seen.has(key)) continue;
    seen.add(key);
    const dw=Math.max(1,Math.round(w*scale)), dh=Math.max(1,Math.round(h*scale));
    for(const deg of rotations){
      const swap=deg===90||deg===270;
      const cv=document.createElement('canvas'); cv.width=swap?dh:dw; cv.height=swap?dw:dh;
      const ctx=cv.getContext('2d',{willReadFrequently:true});
      ctx.fillStyle='#fff'; ctx.fillRect(0,0,cv.width,cv.height);
      if(deg){ ctx.translate(cv.width/2,cv.height/2); ctx.rotate(deg*Math.PI/180); ctx.drawImage(src,-dw/2,-dh/2,dw,dh); }
      else ctx.drawImage(src,0,0,dw,dh);
      try{
        const img=ctx.getImageData(0,0,cv.width,cv.height);
        const r=window.jsQR(img.data,img.width,img.height,{inversionAttempts:'attemptBoth'});
        if(r&&r.data) return String(r.data).trim();
      }catch(e){}
    }
  }
  return '';
}

async function decodeSignQRImage(file){
  const source=await signImageSource(file);
  try{
    if(typeof window.BarcodeDetector==='function'){
      try{
        const detector=new window.BarcodeDetector({formats:['qr_code']});
        const rows=await detector.detect(source.src);
        if(rows&&rows[0]&&rows[0].rawValue) return String(rows[0].rawValue).trim();
      }catch(e){}
    }
    return decodeSignQRWithJSQR(source.src,source.w,source.h);
  }finally{
    try{ source.close(); }catch(e){}
  }
}

async function scanSignImage(ev){
  const input=ev&&ev.target; const file=input&&input.files&&input.files[0];
  if(!file) return;
  const pbox=$('sigParseBox'); if(pbox) pbox.innerHTML='<span class="small muted">正在识别图片中的二维码…</span>';
  try{
    if(!window.jsQR&&typeof window.BarcodeDetector!=='function') throw new Error('二维码解码库未加载');
    const text=await decodeSignQRImage(file);
    if(!text) throw new Error('未识别到二维码，请换清晰图片或粘贴内容');
    if(input) input.value='';
    if(pbox) pbox.innerHTML='';
    const ta=$('sigQrInput'); if(ta) ta.value=text;
    toast('识别成功，正在解析并保存本地缓存…');
    const ok=await previewSignQR('image');
    if(ok){
      toast('已保存本地缓存，正在模拟提交…');
      await submitSigninQR();
    }
  }catch(e){
    if(pbox) pbox.innerHTML=`<div class="tag err">图片识别失败</div> <span class="small muted">${esc(e.message||e)}</span>`;
    toast('二维码识别失败');
  }
}

function signinCacheAgo(ts){
  const s=Math.max(0,Math.floor((Date.now()-Number(ts||0))/1000));
  if(s<60) return s+' 秒前';
  if(s<3600) return Math.floor(s/60)+' 分钟前';
  if(s<86400) return Math.floor(s/3600)+' 小时前';
  return Math.floor(s/86400)+' 天前';
}

async function loadSigninCache(){
  const d=await api('/api/sign/qr/cache?limit=50');
  if(current!=='signin') return;
  SIGNIN.cache=(d&&d.ok&&Array.isArray(d.items))?d.items:[];
  renderSigninCache();
}

function renderSigninCache(){
  const box=$('sigCache'); if(!box) return;
  const items=SIGNIN.cache||[];
  if(!items.length){
    box.innerHTML='<div class="small muted">暂无本地扫码缓存。上传二维码图片或摄像头扫码后会自动保存到本机，供其他账号复用。</div>';
    return;
  }
  box.innerHTML=items.map(it=>{
    const enc=it.enc||'';
    const code=it.code||'';
    const used=Number(it.useCount||0);
    return `<div class="card" style="padding:12px;margin-bottom:8px;border-left:3px solid var(--hi)">
      <div class="row spread wrap" style="gap:6px;align-items:center">
        <b>活动 ${esc(it.activeId||'自动匹配')}</b>
        <span class="tag">${esc(it.source||'local')} · ${esc(signinCacheAgo(it.updatedAt))}</span>
      </div>
      <div class="small muted" style="margin-top:5px;word-break:break-all">
        ${it.courseId?'课程 '+esc(it.courseId)+' · ':''}${enc?'enc <code>'+esc(enc)+'</code>':'<span class="tag warn">无 enc</span>'}${code?' · code <code>'+esc(code)+'</code>':''}${used?' · 已复用 '+used+' 次':''}
      </div>
      <div class="row wrap" style="gap:6px;margin-top:8px">
        <button class="btn sm primary" onclick="useCachedSignQR(${js(it.id)})">用此码给勾选账号排队签到</button>
        <button class="btn sm" onclick="fillCachedSignQR(${js(it.id)})">填入查看</button>
        <button class="btn sm danger" onclick="deleteCachedSignQR(${js(it.id)})">删除</button>
      </div>
    </div>`;
  }).join('');
}

function signinCacheFind(id){ return (SIGNIN.cache||[]).find(x=>String(x.id)===String(id)); }

function fillCachedSignQR(id){
  const it=signinCacheFind(id); if(!it){ toast('缓存不存在，请刷新'); return; }
  if($('sigQrInput')) $('sigQrInput').value=it.raw||it.canonical||'';
  if($('sigActiveId')) $('sigActiveId').value=it.activeId||'';
  if($('sigEnc')) $('sigEnc').value=it.enc||'';
  if($('sigCode')) $('sigCode').value=it.code||'';
  if($('sigCourseId')) $('sigCourseId').value=it.courseId||'';
  const q=$('sigQrPreview'); if(q) q.innerHTML='';
  const r=$('sigResult'); if(r) r.innerHTML='';
  toast('已填入缓存 '+it.id+'，可在顶部勾选账号后提交队列');
}

async function useCachedSignQR(id){
  const it=signinCacheFind(id); if(!it){ toast('缓存不存在，请刷新'); return; }
  toast('使用本地缓存给勾选的 '+(signWatchSelectedAccounts().length)+' 个账号排队模拟扫码…');
  await submitSigninQR({cacheId:id});
}

async function deleteCachedSignQR(id){
  const d=await post('/api/sign/qr/cache/delete',{id});
  if(d&&d.ok){ toast('已删除缓存'); loadSigninCache(); }
  else toast('删除失败：'+((d&&d.message)||''));
}

async function clearSigninCache(){
  if(!confirm('清空全部本地扫码缓存？其他账号将无法复用这些二维码内容。')) return;
  const d=await post('/api/sign/qr/cache/clear',{});
  if(d&&d.ok){ toast('已清空 '+(d.count||0)+' 条缓存'); loadSigninCache(); }
  else toast('清空失败');
}

async function loadSigninQueueStatus(silent){
  const d=await api('/api/sign/queue/status');
  if(current!=='signin') return;
  if(!d||d.ok===false){
    if(!silent){ const m=$('sigQueueMeta'); if(m) m.textContent='读取队列状态失败：'+((d&&(d.message||d.error))||''); }
    return;
  }
  const st=d;
  if(!SIGNIN.watchInitialized){
    const wanted=st.defaultAccounts||[];
    document.querySelectorAll('.sig-watch-acc').forEach(b=>{ b.checked=wanted.includes(b.value); });
    SIGNIN.watchInitialized=true;
  }
  const meta=$('sigQueueMeta');
  if(meta){
    const parts=['队列：'+(st.queueCount||0)];
    if(st.currentAccount) parts.push('当前账号：'+st.currentAccount);
    if(st.lastCacheID) parts.push('当前缓存：'+st.lastCacheID);
    if(st.lastQRAt) parts.push('最近扫码：'+new Date(st.lastQRAt).toLocaleTimeString());
    meta.textContent=parts.join(' · ');
  }
  const box=$('sigWatchEvents');
  if(box){
    const evs=st.events||[];
    if(!evs.length){ box.innerHTML='<span class="small muted">暂无扫码记录。开启持续扫码并扫到老师二维码后会显示在这里。</span>'; }
    else{
      box.innerHTML=evs.slice(0,14).map(ev=>{
        const when=new Date(Number(ev.time)||Date.now()).toLocaleTimeString();
        const cls=ev.kind==='success'?'ok':(ev.kind==='error'?'err':(ev.kind==='found'?'hi':''));
        const kind=ev.kind==='success'?'成功':(ev.kind==='error'?'失败':(ev.kind==='found'?'扫码':'跳过'));
        const src=ev.label==='camera'?'摄像头':(ev.label==='image'?'图片':(ev.label==='manual'?'手动':(ev.label||'')));
        return `<div class="row wrap" style="gap:6px;align-items:center;margin-bottom:4px"><span class="tag ${cls}">${kind}</span><span class="small muted">${esc(when)}</span>${src?'<span class="small muted">'+esc(src)+'</span>':''}${ev.account?'<span class="small"><b>'+esc(ev.account)+'</b></span>':''}<span class="small">${esc(ev.message||'')}</span></div>`;
      }).join('');
    }
  }
  const stamp=(st.lastCacheID||'')+'|'+(st.lastQRAt||0);
  if(st.lastQRAt&&stamp!==SIGNIN.watchCacheStamp){
    SIGNIN.watchCacheStamp=stamp;
    loadSigninCache();
  }
}

async function pageCaptchas(){
  $('content').innerHTML=`<div class="card">
    <div class="row spread" style="margin-bottom:12px"><div><h3 style="margin:0">⚑ 待处理验证码</h3>
      <div class="desc small muted" style="margin-top:4px">刷课遇到验证码/风控时任务停在这里。点「启动验证码」，页面只显示<b>验证码弹窗图片</b>，按提示在图片上点选即可（自动带入该账号登录态，不跳转官方页、无需再登录）。验证通过后点「确认已过并继续任务」，从断点接着刷。</div></div>
      <div class="row" style="gap:6px"><button class="btn sm" onclick="renderCaptchas()">↻ 刷新列表</button><button class="btn sm" onclick="clearResolvedCaptchas()">清除已处理</button></div></div>
    <div id="capList"><div class="empty">加载中…</div></div></div>`;
  renderCaptchas();
}
async function renderCaptchas(){
  const el=$('capList'); if(!el)return;
  const d=await api('/api/captchas'); const items=d.items||[];
  CAP_ITEMS=items;
  _capSig=items.filter(x=>!x.resolved).map(x=>x.id+'|'+x.time).join(',');
  updateCapBadge(d.pending||0);
  if(!items.length){ el.innerHTML='<div class="empty">暂无验证码事件。刷课/作业触发风控时会出现在这里。</div>'; return; }
  const accName=a=>esc((ACCOUNTS.find(x=>x.slug===a)||{}).name||a||'未知账号');
  el.innerHTML=items.map((it,idx)=>`<div class="card" style="margin-bottom:16px;border-left:3px solid ${it.resolved?'var(--ok)':'var(--err)'}">
    <div class="row spread" style="gap:8px;flex-wrap:wrap">
      <div><span class="tag ${it.resolved?'ok':'err'}">${it.resolved?'✓ 已处理':'! 待处理'}</span> <b>${accName(it.account)}</b> <span class="tag">${esc(platLabel(it.platform))}</span> <span class="tag">${esc(it.action||'')}</span></div>
      <span class="small muted">${new Date(it.time).toLocaleString()}${it.taskName?' · '+esc(it.taskName):''}</span></div>
    <div class="small" style="margin:6px 0;word-break:break-all">${esc(it.message)}</div>
    ${(!it.resolved && it.platform==='zhs' && it.rac)?`<div id="capBox${idx}" style="margin:10px 0"></div>`:(!it.resolved?`<div style="margin:8px 0"><button class="btn sm" onclick="window.open(${js(it.url)},'_blank')">↗ 打开验证页</button></div>`:'')}
    ${it.resolved?'':(it.payload?`<div class="row" style="gap:8px;margin-top:8px"><button class="btn primary" onclick="confirmCaptcha(${js(it.id)})">✓ 已在其他浏览器/APP完成验证？点此确认继续</button>
      <span class="small muted">在本页用「启动验证码」通过后会自动续刷，无需点此按钮；只有外部验证才需手动确认。</span></div>`:`<div class="small muted" style="margin-top:8px">（此记录来自课程扫描，没有可续跑的原任务；过完验证码后重新点刷课即可）</div>`)}
    </div>`).join('');
  for(let i=0;i<items.length;i++){
    if(items[i] && items[i].platform==='zhs' && items[i].rac && !items[i].resolved){
      paintCapBox(i);
      if(CAP_SESSION[items[i].id]){ if(CAP_SESSION[items[i].id].state==='starting') capEnsurePoll(items[i].id,i); }
      else capRestoreSession(i);
    }
  }
}

// starting 阶段自动轮询后端会话状态（多次点击/并发时第二个请求会立刻回 starting，靠轮询等到截图）。
function capEnsurePoll(id, idx){
  if(CAP_POLL[id]) return;
  CAP_POLL[id]=setInterval(async()=>{
    const d=await api('/api/captcha/browser/state?id='+encodeURIComponent(id));
    if(d && d.ok && d.session){
      CAP_SESSION[id]=d.session;
      const i=CAP_ITEMS.findIndex(x=>x.id===id);
      if(i>=0) paintCapBox(i);
      if(d.session.state!=='starting' && d.session.state!=='clicking'){ clearInterval(CAP_POLL[id]); delete CAP_POLL[id]; }
      if(captchaAutoResumed(d.session)) return;
    } else { clearInterval(CAP_POLL[id]); delete CAP_POLL[id]; }
  }, 1500);
}
// 页面重新渲染/刷新后，从后端恢复已有会话（比如正在 starting 或已抓到验证码）。
async function capRestoreSession(idx){
  const it=CAP_ITEMS[idx]; if(!it || CAP_SESSION[it.id]) return;
  const d=await api('/api/captcha/browser/state?id='+encodeURIComponent(it.id));
  if(d && d.ok && d.session){
    CAP_SESSION[it.id]=d.session; paintCapBox(idx);
    if(d.session.state==='starting') capEnsurePoll(it.id, idx);
  }
}

function paintCapBox(idx){
  const it=CAP_ITEMS[idx]; if(!it) return;
  const box=document.getElementById('capBox'+idx); if(!box) return;
  const s=CAP_SESSION[it.id];
  if(!s){
    box.innerHTML='<button class="btn primary" onclick="startCaptchaSession('+idx+')">⚑ 启动验证码</button> <span class="small muted">启动后此处只显示验证码弹窗，按提示点击图片即可</span>';
    return;
  }
  if(s.state==='starting'){
    const pct=Math.max(0,Math.min(100,Number(s.progress)||0));
    box.innerHTML=`<div class="row spread" style="gap:8px"><span class="small muted">⏳ ${esc(s.stage||'正在启动验证码浏览器…')}</span><span class="small muted">${pct}%</span></div>
      <div class="bar" style="height:8px;margin:8px 0"><i style="width:${pct}%;transition:width .25s ease"></i></div>
      <div class="small muted">无需刷新页面，捕获到验证码后会自动显示图片。</div>`;
    capEnsurePoll(it.id, idx);
    return;
  }
  if(s.state==='clicking'){ box.innerHTML='<span class="small muted">点击处理中…</span>'; return; }
  if(s.state==='captcha'){
    box.innerHTML=`<div class="small" style="margin-bottom:6px">按提示点击图片：<b>${esc(s.prompt||'')}</b></div>
      <img src="${s.image}" draggable="false" onclick="capImgClick(event,${idx})" style="cursor:crosshair;max-width:100%;display:block;border:1px solid var(--stroke);border-radius:8px;user-select:none">
      <div class="small muted" style="margin-top:6px">在图上点选对应字母，点完会自动刷新验证码；点错可继续点。</div>`;
    return;
  }
  if(s.state==='passed'){
    box.innerHTML=(s.autoResumed?'<span class="tag ok">✓ 验证通过 · 已自动续刷</span>':'<span class="tag ok">✓ 验证通过</span>')+' <span class="small muted">'+esc(s.message||'')+'</span>';
    return;
  }
  if(s.state==='error'){
    box.innerHTML='<span class="tag err">启动失败</span> <span class="small muted">'+esc(s.message||'')+'</span> <button class="btn sm" onclick="startCaptchaSession('+idx+')">↻ 重试</button>';
    return;
  }
  box.innerHTML='<span class="small muted">'+esc(s.message||s.state||'')+'</span>';
}

async function startCaptchaSession(idx){
  const it=CAP_ITEMS[idx]; if(!it) return;
  CAP_SESSION[it.id]={state:'starting'};
  paintCapBox(idx);
  const d=await post('/api/captcha/browser/start',{id:it.id});
  if(d.session){ CAP_SESSION[it.id]=d.session; }
  else { CAP_SESSION[it.id]={state:'error',message:d.message||'启动失败'}; }
  if(d.message && d.ok===false){ toast('启动失败：'+d.message); }
  paintCapBox(idx);
  if(CAP_SESSION[it.id] && CAP_SESSION[it.id].state==='starting') capEnsurePoll(it.id, idx);
}

async function capImgClick(ev, idx){
  const it=CAP_ITEMS[idx]; if(!it) return;
  const s=CAP_SESSION[it.id]; if(!s||s.state!=='captcha') return;
  const img=ev.currentTarget; const r=img.getBoundingClientRect();
  if(!r.width||!r.height||!img.naturalWidth||!img.naturalHeight) return;
  const x=(ev.clientX-r.left)*img.naturalWidth/r.width;
  const y=(ev.clientY-r.top)*img.naturalHeight/r.height;
  s.state='clicking'; paintCapBox(idx);
  const d=await post('/api/captcha/browser/click',{id:it.id,x:x,y:y});
  if(d.session){ CAP_SESSION[it.id]=d.session; }
  else { s.state='captcha'; toast('点击失败：'+(d.message||'')); }
  paintCapBox(idx);
  if(captchaAutoResumed(CAP_SESSION[it.id])) return;
  if(CAP_SESSION[it.id] && CAP_SESSION[it.id].state==='passed'){ toast(CAP_SESSION[it.id].message||'验证通过'); }
}

// 验证码在项目内浏览器中通过 → 后端已自动续跑，前端直接跳到任务池并提示；
// 只有外部验证（官方网页/APP/其他浏览器）才保留手动确认入口。
function captchaAutoResumed(s){
  if(s && s.state==='passed' && s.autoResumed){
    toast('验证通过，已自动继续任务'+(s.taskId?' '+s.taskId:''));
    renderCaptchas();
    go('tasks');
    return true;
  }
  return false;
}

async function confirmCaptcha(id){
  if(!confirm('确认已在验证码窗口完成验证？确认后原任务会从断点继续运行。')) return;
  const d=await post('/api/captcha/confirm',{id});
  if(d.ok){ toast('已确认，任务 '+d.task_id+' 继续运行'); CAP_SESSION[id]={state:'closed'}; renderCaptchas(); go('tasks'); }
  else toast('操作失败：'+(d.message||''));
}
async function clearResolvedCaptchas(){
  const d=await post('/api/captcha/clear-resolved',{});
  toast('已清除 '+(d.count||0)+' 条'); renderCaptchas();
}
// 侧栏角标：待处理验证码数。
function updateCapBadge(n){
  const navBtn=[...document.querySelectorAll('#nav button')].find(b=>(b.getAttribute('onclick')||'').includes('captchas'));
  if(!navBtn) return;
  let b=document.getElementById('capBadge');
  if(n>0){ if(!b){ b=document.createElement('span'); b.id='capBadge'; b.className='nav-badge'; navBtn.appendChild(b); } b.textContent=n; b.style.display='grid'; }
  else if(b){ b.style.display='none'; }
}

/* ---------- 设置（答题来源） ---------- */
// 每项配置的作用说明（key 对应 config.ini 的 key）。
const CFG_DESC={
  zhs_jobs:'知到视频刷课并发课程数。注意：同账号不要>1，多开会触发多窗口(-10)与验证码(-12)，建议保持 1。',
  zhs_speed:'知到视频倍速。协议实测 4x 安全；太高或多线程易风控。',
  zhs_ai_speed:'AI 智课(polymas)专用倍速，不受视频令牌互斥限制，可用更高倍速；不写死，改这里即可。',
  learn_optional:'知到是否学习"可选任务"章节。',
  video_threshold:'AI 视频判定阈值(百分比)，低于该值视为需刷。',
  icve_jobs:'智慧职教并发数。', icve_speed:'智慧职教倍速（锁定 1.0 防风控）。',
  chaoxing_jobs:'学习通单账号并发线程数（章节内任务点按此线程数并发）。', chaoxing_speed:'学习通倍速（锁定 1.0；学习通靠多线程提速，不建议倍速）。',
  adaptive:'是否按响应情况自动调整请求速率，降低风控概率。',
  rest_every:'每刷 N 个章节休息一次，0=不休息。', rest_seconds:'每次休息的随机秒数区间，如 15-30。',
  night_off:'夜间暂停刷课。', night_from:'夜间暂停起始小时(0-23)。', night_to:'夜间暂停结束小时(0-23)。',
  max_per_day:'每天最多刷的视频/任务数，0=不限。', device_tag:'设备标识，用于伪装固定客户端。可从预设选择（Chrome/Edge/Safari + 系统），也可自定义。',
  lan_mode:'内网开放：开启后服务监听 0.0.0.0，局域网设备可访问（设置后需重启服务生效）。请仅在可信网络内开启。', port:'Web 服务监听端口（设置后需重启服务生效）。',
  enable:'是否启用作业功能。', threshold:'作业达标分数阈值。', max_submit:'单份作业最大提交次数。', require_all:'要求全部题目都有答案才提交（避免缺答被判错）。',
  enabled:'启用题库/AI/验证码自动通关。', token:'题库 API 密钥（脱敏显示；不改请保持原样，填新值才会覆盖）。',
  url:'题库查询接口地址。', endpoint:'AI 接口地址(OpenAI 兼容，含 /v1)。', key:'AI API 密钥（脱敏显示；不改请保持原样，填新值才会覆盖）。',
  model:'AI 模型名；点「获取模型列表」会从接口 /models 加载候选，可下拉选择，也保留手动输入。', backup_providers:'备用 AI 服务商 JSON（主服务失败时切换）。', batch:'AI 一次批量提问的题数，1=逐题。',
  min_interval:'AI 两次请求最小间隔(秒)，防限流。', image_mode:'题目含图片时的处理模式。', query_delay:'AI 单题补问延迟(秒)。',
  ocr_url:'验证码 OCR 服务地址（配合验证码自动通关）。', verbose:'是否输出详细日志。', color:'日志是否带颜色。'
};
const CFG_GROUP_DESC={
  zhs:'智慧树/知到含视频课与 AI 智课两类：视频课易风控用低倍速+单线程；AI 智课可高倍速。',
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
  const PLAT_NAMES={zhs:'🌿 智慧树/知到（zhs）',icve:'🎓 智慧职教（icve）',chaoxing:'📚 学习通（chaoxing）',
    global:'⚙️ 通用 / 限速行为',homework:'📝 作业',bank:'🧠 题库 / AI 答题 / 验证码'};
  const order=['zhs','icve','chaoxing','global','homework','bank'];
  const groups={}; items.forEach(f=>{(groups[f.platform||'global']=groups[f.platform||'global']||[]).push(f);});
  const keys=order.filter(k=>groups[k]).concat(Object.keys(groups).filter(k=>!order.includes(k)));
  const field=f=>{
    const isAIModel=f.section==='ai_answer'&&f.key==='model';
    const isAIEndpoint=f.section==='ai_answer'&&f.key==='endpoint';
    return `<div style="padding:8px 0;border-bottom:1px solid var(--stroke)">
    <div class="row"${isAIModel?' style="flex-wrap:wrap"':''}><label style="min-width:190px">${esc(f.label)}${f.locked?' 🔒':''}${f.secret?' <span class="small muted">(密钥)</span>':''}</label>
    ${f.type==='bool'?`<input type="checkbox" data-k="${esc(f.key)}" data-s="${esc(f.section)}" ${f.value==='true'?'checked':''} ${f.locked?'disabled':''}>`
      :`<input type="${f.secret?'password':'text'}" data-k="${esc(f.key)}" data-s="${esc(f.section)}" value="${esc(f.value)}" style="flex:1;min-width:0;padding:7px" ${f.locked?'disabled':''}${f.secret?' placeholder="不改请保持原样"':''}${f.key==='device_tag'?' list="deviceTagPresets"':''}${isAIModel?' list="aiModelList" autocomplete="off" placeholder="可点右侧获取模型列表"':''}${isAIEndpoint?' oninput="clearAIModelChoices()"':''}>${isAIModel?'<button type="button" class="btn sm" id="aiModelFetchBtn" onclick="fetchAIModels()" title="请求接口的 /models 获取可选模型">获取模型列表</button>':''}`}</div>
    ${CFG_DESC[f.key]?`<div class="small muted" style="margin-left:190px;margin-top:2px;line-height:1.4">${esc(CFG_DESC[f.key])}</div>`:''}
    ${isAIModel?'<div class="small muted ai-model-status" id="aiModelStatus"></div>':''}
    </div>`;
  };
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
  </datalist><datalist id="aiModelList"></datalist>`;
  window._AI_MODELS=[];
  const st=$('aiModelStatus'); if(st) st.textContent='可从接口获取模型列表；获取后会作为模型输入框的下拉候选，也保留手动输入。';
}
function clearAIModelChoices(){
  window._AI_MODELS=[];
  const dl=$('aiModelList'); if(dl) dl.innerHTML='';
  const st=$('aiModelStatus'); if(st) st.textContent='AI 接口地址已修改，请重新点「获取模型列表」。';
}
async function fetchAIModels(){
  const model=document.querySelector('#cfgList [data-s="ai_answer"][data-k="model"]');
  const endpointEl=document.querySelector('#cfgList [data-s="ai_answer"][data-k="endpoint"]');
  const keyEl=document.querySelector('#cfgList [data-s="ai_answer"][data-k="key"]');
  const btn=$('aiModelFetchBtn'), st=$('aiModelStatus');
  if(!model||!endpointEl) return;
  const endpoint=(endpointEl.value||'').trim();
  if(!endpoint){ if(st) st.textContent='请先填写 AI 接口地址。'; toast('请先填写 AI 接口地址'); endpointEl.focus(); return; }
  if(btn){ if(btn.disabled) return; btn.disabled=true; btn.textContent='获取中…'; }
  if(st) st.textContent='正在请求 '+endpoint.replace(/https?:\/\//,'')+'/models …';
  try{
    const d=await post('/api/ai/models',{endpoint,key:keyEl?keyEl.value:''});
    if(!d||d.ok!==true||!Array.isArray(d.models)){
      const msg=(d&&(d.error||d.message))||'获取模型列表失败';
      if(st) st.textContent='获取失败：'+msg;
      toast('获取失败：'+msg);
      return;
    }
    const models=[...new Set(d.models.map(x=>String(x||'').trim()).filter(Boolean))];
    window._AI_MODELS=models;
    const dl=$('aiModelList'); if(dl) dl.innerHTML=models.map(m=>`<option value="${esc(m)}"></option>`).join('');
    const cur=(model.value||'').trim();
    let picked='';
    if(!cur && models.length){ model.value=models[0]; picked=models[0]; }
    if(st){
      st.textContent=`已获取 ${models.length} 个模型`;
      if(picked) st.textContent+=`，已自动填入「${picked}」`;
      else if(cur && !models.includes(cur)) st.textContent+='；当前填写的模型不在列表中，可清空后从下拉重新选择';
      else st.textContent+='；点击模型输入框即可从下拉列表选择';
    }
    toast(`已获取 ${models.length} 个模型`+(picked?'，已自动选择 '+picked:''));
  }finally{
    if(btn){ btn.disabled=false; btn.textContent='获取模型列表'; }
  }
}
async function saveCfg(){
  const items=[...document.querySelectorAll('#cfgList [data-k]')].map(el=>({section:el.dataset.s,key:el.dataset.k,value:el.type==='checkbox'?(el.checked?'true':'false'):el.value}));
  const d=await post('/api/config/save',{items}); toast(d.ok?`已保存 ${d.count} 项 · 运行中任务已实时生效`:'保存失败');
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
/* ---------- 题库（三合一：题库缓存 / 手动题库 / AI 题库） ---------- */
// 答案格式样例：写题库时按题型填写，系统提交时自动适配。
const ANSWER_FORMAT_HELP=`<div class="small muted" style="line-height:1.7;margin:6px 0 10px;padding:8px 10px;background:var(--bg);border-radius:8px">
  <b style="color:var(--text)">答案格式样例：</b><br>
  · 单选题：写选项内容，如 <code>人工智能</code>；也可写字母 <code>A</code> 或选项ID<br>
  · 多选题：多个答案用 <code>#</code> 或逗号/顿号/空格分隔，如 <code>A#B#C</code>（题库里常见的格式）、<code>选项一#选项二</code>、<code>A,B,D</code><br>
  · 判断题：写 <code>正确</code> / <code>错误</code>（也接受 对/错、true/false、√/×）<br>
  · 填空题：多个空用 <code>#</code> 或逗号分隔，如 <code>北京#2024</code> 或 <code>北京,2024</code><br>
  <span style="color:var(--hi)"># 是题库标准分隔符，系统会自动识别；也支持逗号/顿号/分号/换行/空格。建议写选项文字，避免用会变化的数字ID。</span></div>`;
// 导出题库缓存为 JSON 文件下载。
async function exportBank(){
  const d=await api('/api/bank/export');
  if(!d.ok){ toast('导出失败'); return; }
  const blob=new Blob([JSON.stringify(d.bank||{},null,2)],{type:'application/json'});
  const a=document.createElement('a'); a.href=URL.createObjectURL(blob);
  a.download='coursehub-question-bank-'+new Date().toISOString().slice(0,10)+'.json';
  document.body.appendChild(a); a.click(); document.body.removeChild(a); URL.revokeObjectURL(a.href);
  toast('已导出 '+(d.count||0)+' 条题库');
}
// 导入题库弹窗：粘贴 JSON（{题型|题干:答案}）选择目标。
function showImportBank(){
  showInfoModal('导入题库', `<div class="small muted" style="line-height:1.6;margin-bottom:8px">粘贴题库 JSON（格式 <code>{"题型|题干":"答案"}</code>，兼容纯 <code>{"题干":"答案"}</code>），选择导入目标后合并到本地缓存。</div>
    <select id="ibTarget" style="width:100%;margin-bottom:8px"><option value="shared">共享题库（所有账号）</option>${ACCOUNTS.map(a=>`<option value="${esc(a.slug)}">档案：${esc(a.name)}</option>`).join('')}</select>
    <textarea id="ibJson" placeholder='{"1|什么是人工智能？":"计算机科学的一个分支"}' style="width:100%;min-height:160px;font-family:monospace"></textarea>
    <div class="row" style="justify-content:flex-end;margin-top:10px"><button class="btn primary" onclick="doImportBank()">导入</button></div>`);
}
async function doImportBank(){
  const text=($('ibJson')?.value||'').trim(); if(!text){ toast('请粘贴题库 JSON'); return; }
  let bank; try{ bank=JSON.parse(text); }catch(e){ toast('JSON 格式错误：'+e.message); return; }
  if(!bank||typeof bank!=='object'||Array.isArray(bank)){ toast('JSON 应为对象（题干→答案）'); return; }
  const target=($('ibTarget')?.value||'shared');
  const d=await post('/api/bank/import',{target,bank});
  if(d.ok){ closeInfoModal(); toast('已导入 '+d.count+' 条到 '+target); pageBanks(); }
  else toast('导入失败：'+(d.message||''));
}
function setBankTab(t){ window._bankTab=t; pageBanks(); }
async function pageBanks(){
  const tab=window._bankTab||'all';
  const tabs=[['all','🔍 全部搜索'],['cache','题库缓存'],['manual','手动题库'],['ai','AI 题库']];
  const tabBar=`<div class="row wrap" style="gap:8px;margin-bottom:14px">${tabs.map(([k,n])=>`<button class="btn sm ${k===tab?'primary':''}" onclick="setBankTab(${js(k)})">${n}</button>`).join('')}<span class="spacer"></span><button class="btn sm" onclick="exportBank()">⬇ 导出题库</button><button class="btn sm" onclick="showImportBank()">⬆ 导入题库</button><button class="btn sm" onclick="pageBanks()">↻</button></div>`;
  $('content').innerHTML=`<div class="card">${tabBar}<div id="bankContent"><div class="empty">加载中…</div></div></div>`;
  if(tab==='all'){
    // 三个题库一起加载，统一搜索。
    const [cacheD,manualD,aiD]=await Promise.all([api('/api/bank-cache'),api('/api/manual-answers'),api('/api/ai-answers')]);
    window._ALL_BANKS={
      cache:cacheD.items||[],
      manual:manualD.answers||{},
      ai:aiD.answers||{},
    };
    $('bankContent').innerHTML=`<div class="desc small muted" style="margin-bottom:10px">同时搜索题库缓存、手动题库、AI 题库三个来源，输入关键字即可跨库查找。</div>
      <div class="row" style="gap:8px;margin-bottom:10px"><input id="bkQ" placeholder="跨三个题库搜索题干/答案" style="flex:1;padding:7px" oninput="renderAllBank()"><span class="small muted" id="bkN"></span></div><div id="bkList"></div>`;
    renderAllBank();
  } else if(tab==='cache'){
    const d=await api('/api/bank-cache'); window._BANK=d.items||[];
    $('bankContent').innerHTML=`<div class="desc small muted" style="margin-bottom:10px">刷课/做作业查过的题目答案自动缓存，下次直接命中（优先级最高）。</div>
      <div class="row" style="gap:8px;margin-bottom:10px"><input id="bkQ" placeholder="搜索题干/答案" style="flex:1;padding:7px" oninput="renderBankTable()"><span class="small muted" id="bkN"></span></div><div id="bkList"></div>`;
    renderBankTable();
  } else {
    const url=tab==='manual'?'/api/manual-answers':'/api/ai-answers';
    const d=await api(url); const ans=d.answers||{};
    window._BANK_MAP=ans;
    const desc=tab==='manual'?'题库和 AI 都查不到时使用，题干支持关键字匹配。':'AI 答过的题自动落盘，下次直接命中，避免重复付费请求。';
    const addRow=tab==='manual'?`<div class="row wrap" style="gap:8px;margin:12px 0"><button class="btn primary" onclick="showAddManual()">＋ 新增题目</button><input id="mqT" placeholder="题目（完整或关键字，回车快速添加）" style="flex:2 1 160px;min-width:0;padding:8px" onkeydown="if(event.key==='Enter')saveManual()"><input id="mqA" placeholder="答案（多选：A,B,D）" style="flex:1 1 120px;min-width:0;padding:8px" onkeydown="if(event.key==='Enter')saveManual()"><button class="btn" onclick="saveManual()">快速添加</button></div>`:'';
    $('bankContent').innerHTML=`<div class="desc small muted" style="margin-bottom:10px">${desc}</div>${addRow}
      <div class="row" style="gap:8px;margin-bottom:10px"><input id="bkQ" placeholder="搜索题干/答案" style="flex:1;padding:7px" oninput="renderBankMap()"><span class="small muted" id="bkN"></span></div><div id="bkList"></div>`;
    renderBankMap(tab==='manual');
  }
}
// 全部搜索：跨三个题库查找，结果标注来源，点击可跳到对应库编辑。
function renderAllBank(){
  const q=($('bkQ')?.value||'').toLowerCase().trim();
  const B=window._ALL_BANKS||{cache:[],manual:{},ai:{}};
  const out=[];
  const hit=(text)=>!q||String(text||'').toLowerCase().includes(q);
  // 题库缓存
  (B.cache||[]).forEach(r=>{ if(hit(r.title)||hit(r.answer)) out.push({lib:'cache',libName:'题库缓存',title:r.title,answer:r.answer,qtype:r.qtype,account:r.account}); });
  // 手动题库
  Object.keys(B.manual||{}).forEach(k=>{ if(hit(k)||hit(B.manual[k])) out.push({lib:'manual',libName:'手动题库',title:k,answer:B.manual[k]}); });
  // AI 题库
  Object.keys(B.ai||{}).forEach(k=>{ if(hit(k)||hit(B.ai[k])) out.push({lib:'ai',libName:'AI 题库',title:k,answer:B.ai[k]}); });
  if($('bkN'))$('bkN').textContent=`${out.length} 条`+(q?`（缓存${out.filter(r=>r.lib==='cache').length} / 手动${out.filter(r=>r.lib==='manual').length} / AI${out.filter(r=>r.lib==='ai').length}）`:'');
  const el=$('bkList'); if(!el)return;
  const libTag={cache:'',manual:'ok',ai:'warn'};
  el.innerHTML=out.length?`<table class="bankTable"><thead><tr><th>题库</th><th>题干</th><th>答案</th><th>题型</th><th></th></tr></thead><tbody>${out.map(r=>`<tr><td data-label="题库"><span class="tag ${libTag[r.lib]||''}">${esc(r.libName)}</span></td><td data-label="题干">${esc(r.title)}</td><td data-label="答案">${esc(r.answer)}</td><td class="small muted" data-label="题型">${esc(r.qtype||'')}${esc(r.account?' · '+r.account:'')}</td><td data-label=""><button class="btn sm" onclick="jumpToBankEdit('${r.lib}',${js(r.title)},${js(r.answer)})">编辑</button></td></tr>`).join('')}</tbody></table>`:`<div class="empty">${q?'三个题库中都没有找到':'输入关键字跨三个题库搜索'}</div>`;
}
// 从全部搜索跳到对应题库并定位该条（切 tab 后填入搜索框）。
function jumpToBankEdit(lib,title,answer){
  const tabMap={cache:'cache',manual:'manual',ai:'ai'};
  window._bankTab=tabMap[lib]||'cache';
  window._jumpQuery=title;
  pageBanks().then(()=>{ const q=$('bkQ'); if(q){ q.value=title; q.dispatchEvent(new Event('input')); } });
}
function renderBankTable(){
  const q=($('bkQ')?.value||'').toLowerCase();
  const rows=(window._BANK||[]).filter(r=>(r.title||'').toLowerCase().includes(q)||(r.answer||'').toLowerCase().includes(q));
  if($('bkN'))$('bkN').textContent=`${rows.length} 条`;
  const el=$('bkList'); if(!el)return;
  el.innerHTML=rows.length?`<table class="bankTable"><thead><tr><th>题干</th><th>答案</th><th>题型</th><th>来源</th><th></th></tr></thead><tbody>${rows.map(r=>{const oi=window._BANK.indexOf(r);return `<tr><td data-label="题干">${esc(r.title)}</td><td data-label="答案">${esc(r.answer)}</td><td data-label="题型"><span class="tag">${esc(r.qtype||'—')}</span></td><td class="small muted" data-label="来源">${esc(r.account)}</td><td data-label=""><button class="btn sm" onclick="editCacheBank(${oi})">改</button> <button class="btn sm danger" onclick="delCacheBank(${oi})">删</button></td></tr>`}).join('')}</tbody></table>`:'<div class="empty">暂无缓存</div>';
}
function renderBankMap(editable){
  const q=($('bkQ')?.value||'').toLowerCase(); const m=window._BANK_MAP||{};
  const ks=Object.keys(m).filter(k=>k.toLowerCase().includes(q)||String(m[k]).toLowerCase().includes(q));
  if($('bkN'))$('bkN').textContent=`${ks.length} 条`;
  const el=$('bkList'); if(!el)return;
  const isAI=window._bankTab==='ai';
  el.innerHTML=ks.length?ks.map(k=>`<div class="row spread" style="padding:7px 0;border-bottom:1px solid var(--stroke)"><div style="flex:1;min-width:0"><div style="word-break:break-all">${esc(k)}</div><div class="small muted">→ ${esc(m[k])}</div></div><div class="row" style="gap:6px"><button class="btn sm" onclick="editMapBank(${js(k)})">改</button><button class="btn sm danger" onclick="delMapBank(${js(k)})">删</button></div></div>`).join(''):'<div class="empty">暂无条目</div>';
}
// 题库缓存（cache）编辑/删除：source 来自 ScanBankCache 的相对路径。
function editCacheBank(i){
  const r=(window._BANK||[])[i]; if(!r)return;
  const key=(r.qtype?r.qtype+'|':'')+r.title;
  showInfoModal('编辑题库', `<div class="small muted" style="margin-bottom:8px">来源：${esc(r.source||'')}</div>
    <label class="small">题干（key）</label><input id="ebKey" value="${esc(key)}" style="width:100%;margin-bottom:8px">
    <label class="small">答案</label><input id="ebAns" value="${esc(r.answer)}" style="width:100%">
    ${ANSWER_FORMAT_HELP}
    <div class="row" style="justify-content:flex-end;margin-top:12px"><button class="btn primary" onclick="doEditCacheBank(${js(r.source||'')},${js(key)})">保存</button></div>`);
}
async function doEditCacheBank(source,oldKey){
  const newKey=$('ebKey')?.value.trim()||oldKey, answer=$('ebAns')?.value.trim()||'';
  const d=await post('/api/bank/edit',{source,oldKey,newKey,answer});
  if(d.ok){closeInfoModal();toast('已保存');pageBanks();}else toast('失败：'+(d.message||''));
}
async function delCacheBank(i){
  const r=(window._BANK||[])[i]; if(!r)return;
  if(!confirm('删除这条题库？\n'+r.title))return;
  const key=(r.qtype?r.qtype+'|':'')+r.title;
  const d=await post('/api/bank/delete',{source:r.source||'',key});
  if(d.ok){toast('已删除');pageBanks();}else toast('失败：'+(d.message||''));
}
// 手动/AI 题库编辑/删除。
function editMapBank(k){
  const v=(window._BANK_MAP||{})[k]||'';
  showInfoModal('编辑条目', `<label class="small">题干（key）</label><input id="mbKey" value="${esc(k)}" style="width:100%;margin-bottom:8px">
    <label class="small">答案</label><input id="mbAns" value="${esc(v)}" style="width:100%">
    ${ANSWER_FORMAT_HELP}
    <div class="row" style="justify-content:flex-end;margin-top:12px"><button class="btn primary" onclick="doEditMapBank(${js(k)})">保存</button></div>`);
}
async function doEditMapBank(oldKey){
  const newKey=$('mbKey')?.value.trim()||oldKey, answer=$('mbAns')?.value.trim()||'';
  let d;
  if(window._bankTab==='ai') d=await post('/api/ai-bank/edit',{oldKey,newKey,answer});
  else d=await post('/api/manual-answers/save',{title:newKey,answer});
  // 手动题库改名时删掉旧 key
  if(d.ok && window._bankTab!=='ai' && newKey!==oldKey) await post('/api/manual-answers/save',{title:oldKey,answer:''});
  if(d.ok){closeInfoModal();toast('已保存');pageBanks();}else toast('失败：'+(d.message||''));
}
async function delMapBank(k){
  if(!confirm('删除这条？\n'+k))return;
  let d;
  if(window._bankTab==='ai') d=await post('/api/ai-bank/delete',{key:k});
  else d=await post('/api/manual-answers/save',{title:k,answer:''});
  if(d.ok){toast('已删除');pageBanks();}else toast('失败：'+(d.message||''));
}
function showAddManual(){
  showInfoModal('新增手动题库', `<div class="small muted" style="line-height:1.6;margin-bottom:10px">题干支持关键字匹配。答案按格式样例填写，提交时自动归一。</div>
    <label class="small">题目 / 关键字</label><input id="amQ" style="width:100%;margin-bottom:8px" placeholder="如：马克思主义的三个组成部分">
    <label class="small">答案</label><input id="amA" style="width:100%" placeholder="如：马克思主义哲学，政治经济学，科学社会主义">
    ${ANSWER_FORMAT_HELP}
    <div class="row" style="justify-content:flex-end;margin-top:12px"><button class="btn primary" onclick="doAddManual()">保存</button></div>`);
}
async function doAddManual(){
  const t=($('amQ')?.value||'').trim(), a=($('amA')?.value||'').trim();
  if(!t){toast('请填题目');return;}
  if(!a){toast('请填答案');return;}
  const d=await post('/api/manual-answers/save',{title:t,answer:a});
  if(d.ok){closeInfoModal();toast('已添加');pageBanks();}else toast('失败');
}
async function saveManual(){ const t=$('mqT').value.trim(),a=$('mqA').value.trim(); if(!t){toast('请填题目');return;} if(!a){toast('请填答案');return;} await post('/api/manual-answers/save',{title:t,answer:a}); pageBanks(); }

/* ---------- 主题 ---------- */
/* ---------- 自定义下拉组件（替代原生 select 弹层） ---------- */
let _cselectOpen=null,_cselectHighlight=-1,_cselectScheduled=false;
function ensureCSelectMenu(){
  let m=document.getElementById('cselectMenu');
  if(!m){ m=document.createElement('div'); m.id='cselectMenu'; m.className='cselect-menu'; m.setAttribute('role','listbox'); document.body.appendChild(m); }
  return m;
}
function syncCustomSelect(select){
  const c=select&&select._cselect; if(!c)return;
  const opt=select.options[select.selectedIndex];
  c.label.textContent=opt?opt.textContent:'';
  const dis=!!select.disabled;
  c.wrap.classList.toggle('cselect-disabled',dis);
  c.trigger.disabled=dis;
  c.wrap.style.display=select.style.display==='none'?'none':'';
  const open=!!(_cselectOpen&&_cselectOpen.select===select);
  c.wrap.classList.toggle('cselect-open',open);
  c.trigger.setAttribute('aria-expanded',open?'true':'false');
}
function syncAllCustomSelects(){
  document.querySelectorAll('select.cselect-native').forEach(select=>{
    if(!select._cselect)return;
    syncCustomSelect(select);
    if(_cselectOpen&&_cselectOpen.select===select){
      const sig=Array.from(select.options).map(o=>o.value+'|'+o.textContent+'|'+(o.disabled?1:0)).join('\u0001');
      if(sig!==_cselectOpen.sig) openCustomSelect(select,false);
    }
  });
  if(_cselectOpen&&!_cselectOpen.select.isConnected) closeCustomSelect();
}
function enhanceCustomSelect(select){
  if(!select||select._cselect||select.classList.contains('cselect-native')||select.multiple||select.size>1)return;
  const parent=select.parentNode; if(!parent)return;
  const wrap=document.createElement('div'); wrap.className='cselect-wrap';
  if(select.classList.contains('global-acc')||select.id==='dashAcc'||select.id==='accSel') wrap.classList.add('cselect-lg','cselect-global');
  else if(select.closest('.account-picker')||select.id==='hKind') wrap.classList.add('cselect-lg');
  ['width','minWidth','maxWidth','flex','flexGrow','flexShrink','flexBasis','margin','marginTop','marginRight','marginBottom','marginLeft'].forEach(k=>{ if(select.style[k]) wrap.style[k]=select.style[k]; });
  if(select.style.flex&&String(select.style.flex).includes('1')) wrap.classList.add('cselect-flex');
  const cs=getComputedStyle(select);
  if(!select.style.minWidth&&cs.minWidth&&cs.minWidth!=='0px'&&cs.minWidth!=='auto') wrap.style.minWidth=cs.minWidth;
  parent.insertBefore(wrap,select);
  wrap.appendChild(select);
  select.classList.add('cselect-native'); select.setAttribute('aria-hidden','true'); select.tabIndex=-1;
  const trigger=document.createElement('button'); trigger.type='button'; trigger.className='cselect-trigger';
  trigger.setAttribute('aria-haspopup','listbox'); trigger.setAttribute('aria-expanded','false');
  const label=document.createElement('span'); label.className='cselect-value';
  const caret=document.createElement('span'); caret.className='cselect-caret';
  trigger.append(label,caret); wrap.appendChild(trigger);
  select._cselect={wrap,trigger,label};
  syncCustomSelect(select);
  trigger.addEventListener('click',e=>{
    e.preventDefault(); e.stopPropagation();
    if(Date.now()-(select._cselectIgnoreClick||0)<250)return;
    if(select.disabled)return;
    if(_cselectOpen&&_cselectOpen.select===select) closeCustomSelect(true); else openCustomSelect(select,false);
  });
  trigger.addEventListener('keydown',e=>{
    if(['ArrowDown','ArrowUp','Enter',' '].includes(e.key)){
      e.preventDefault(); e.stopPropagation();
      select._cselectIgnoreClick=Date.now();
      openCustomSelect(select,true);
    }
  });
  select.addEventListener('change',()=>syncCustomSelect(select));
}
function enhanceAllSelects(){ document.querySelectorAll('select:not(.cselect-native)').forEach(enhanceCustomSelect); }
function scheduleEnhanceSelects(){ if(_cselectScheduled)return; _cselectScheduled=true; requestAnimationFrame(()=>{ _cselectScheduled=false; enhanceAllSelects(); syncAllCustomSelects(); }); }
function positionCSelectMenu(menu,wrap){
  const r=wrap.getBoundingClientRect();
  const maxW=Math.max(140,window.innerWidth-16);
  const w=Math.min(Math.max(r.width,180),maxW);
  const maxH=Math.min(320,window.innerHeight*0.6);
  menu.style.width=w+'px'; menu.style.left=Math.max(8,Math.min(r.left,window.innerWidth-w-8))+'px';
  menu.style.maxHeight=maxH+'px'; menu.style.top='0px'; menu.style.visibility='hidden'; menu.classList.add('open');
  const mh=Math.min(menu.scrollHeight,maxH);
  let top=r.bottom+6;
  if(top+mh>window.innerHeight-8 && r.top-6-mh>=8) top=r.top-6-mh;
  top=Math.max(8,Math.min(top,window.innerHeight-mh-8));
  menu.style.top=top+'px'; menu.style.visibility='';
}
function openCustomSelect(select,fromKeyboard){
  if(!select||select.disabled)return;
  closeCustomSelect();
  const c=select._cselect; if(!c)return;
  const menu=ensureCSelectMenu(); menu.innerHTML='';
  const opts=Array.from(select.options);
  if(!opts.length){ menu.innerHTML='<div class="cselect-empty">暂无可选项</div>'; }
  else{
    opts.forEach((opt,i)=>{
      const b=document.createElement('button'); b.type='button'; b.className='cselect-option'+(i===select.selectedIndex?' selected':'');
      b.disabled=!!opt.disabled; b.dataset.index=String(i); b.setAttribute('role','option'); b.setAttribute('aria-selected',i===select.selectedIndex?'true':'false');
      b.textContent=opt.textContent||' ';
      b.addEventListener('click',e=>{ e.preventDefault(); e.stopPropagation(); chooseCustomOption(select,i); });
      b.addEventListener('mouseenter',()=>setCSelectHighlight(i,false));
      menu.appendChild(b);
    });
  }
  const sig=opts.map(o=>o.value+'|'+o.textContent+'|'+(o.disabled?1:0)).join('\u0001');
  _cselectOpen={select,menu,sig}; _cselectHighlight=select.selectedIndex;
  c.wrap.classList.add('cselect-open'); c.trigger.setAttribute('aria-expanded','true');
  positionCSelectMenu(menu,c.wrap);
  if(fromKeyboard){
    const items=[...menu.querySelectorAll('.cselect-option:not(:disabled)')];
    const sel=menu.querySelector('.cselect-option.selected:not(:disabled)')||items[0];
    if(sel) sel.focus();
  }
}
function setCSelectHighlight(i,scroll){
  if(!_cselectOpen)return;
  const opts=[..._cselectOpen.menu.querySelectorAll('.cselect-option')];
  _cselectHighlight=i;
  opts.forEach((b,idx)=>b.classList.toggle('highlight',idx===i));
  if(scroll&&opts[i]) opts[i].scrollIntoView({block:'nearest'});
}
function moveCSelectHighlight(delta){
  if(!_cselectOpen)return;
  const opts=[..._cselectOpen.menu.querySelectorAll('.cselect-option')];
  if(!opts.length)return;
  let i=_cselectHighlight;
  for(let step=0;step<opts.length;step++){
    i=(i+delta+opts.length)%opts.length;
    if(!opts[i].disabled){ setCSelectHighlight(i,true); if(_cselectOpen.menu.contains(document.activeElement)) opts[i].focus(); break; }
  }
}
function chooseCustomOption(select,index){
  const opt=select.options[index]; if(!opt||opt.disabled)return;
  const changed=select.value!==opt.value;
  select.selectedIndex=index;
  syncCustomSelect(select);
  closeCustomSelect(true);
  if(changed){ select.dispatchEvent(new Event('input',{bubbles:true})); select.dispatchEvent(new Event('change',{bubbles:true})); }
}
function closeCustomSelect(refocus){
  if(!_cselectOpen)return;
  const {select,menu}=_cselectOpen;
  menu.classList.remove('open'); _cselectOpen=null; _cselectHighlight=-1;
  if(select&&select._cselect){
    select._cselect.wrap.classList.remove('cselect-open'); select._cselect.trigger.setAttribute('aria-expanded','false');
    if(refocus&&select.isConnected){ try{select._cselect.trigger.focus();}catch(e){} }
  }
}
document.addEventListener('click',e=>{ if(!_cselectOpen)return; if(e.target.closest&&(e.target.closest('#cselectMenu')||e.target.closest('.cselect-wrap')))return; closeCustomSelect(); });
document.addEventListener('keydown',e=>{
  if(!_cselectOpen)return;
  const inMenu=e.target&&e.target.closest&&e.target.closest('#cselectMenu');
  if(e.key==='Escape'){ e.preventDefault(); closeCustomSelect(true); }
  else if(e.key==='ArrowDown'){ e.preventDefault(); moveCSelectHighlight(1); }
  else if(e.key==='ArrowUp'){ e.preventDefault(); moveCSelectHighlight(-1); }
  else if(e.key==='Enter'&&!inMenu){ const idx=_cselectHighlight; if(idx>=0){ e.preventDefault(); chooseCustomOption(_cselectOpen.select,idx); } }
});
window.addEventListener('resize',()=>{ if(_cselectOpen&&_cselectOpen.select._cselect) positionCSelectMenu(_cselectOpen.menu,_cselectOpen.select._cselect.wrap); });
window.addEventListener('scroll',e=>{ if(!_cselectOpen)return; if(e.target&&e.target.id==='cselectMenu')return; closeCustomSelect(); },true);
function initCustomSelects(){
  enhanceAllSelects();
  new MutationObserver(()=>scheduleEnhanceSelects()).observe(document.body,{childList:true,subtree:true,attributes:true,attributeFilter:['disabled']});
  setInterval(syncAllCustomSelects,250);
  scheduleEnhanceSelects();
}

function applyThemeChrome(t){
  document.documentElement.dataset.theme=t;
  document.documentElement.style.colorScheme=t;
  const meta=$('themeColor'); if(meta) meta.content=t==='dark'?'#0b1220':'#f4f7fb';
}
function initTheme(){ applyThemeChrome(localStorage.getItem('ch-theme')||'dark'); }
$('themeBtn')&&$('themeBtn').addEventListener('click',()=>{ const t=document.documentElement.dataset.theme==='dark'?'light':'dark'; applyThemeChrome(t); localStorage.setItem('ch-theme',t); });

initTheme(); initCustomSelects(); refresh();

// 全局轮询待处理验证码：任何页面被 -12 拦截后，侧栏「验证码」角标自动出现；
// 正在验证码页时，新增待处理项自动刷新列表（无需手动点「刷新列表」）。
setInterval(async()=>{
  try{
    api('/api/health').then(setHealthUI).catch(()=>{});
    const d=await api('/api/captchas');
    if(!d || d.ok===false) return;
    updateCapBadge(d.pending||0);
    const items=(d.items||[]).filter(x=>!x.resolved);
    const sig=items.map(x=>x.id+'|'+x.time).join(',');
    if(current==='captchas'){
      if(sig!==_capSig){ renderCaptchas(); }
    } else { _capSig=sig; }
  }catch(e){}
}, 3000);
