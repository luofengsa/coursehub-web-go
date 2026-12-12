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
  const has=Object.prototype.hasOwnProperty.call(window,'pageAccount_'+page);
  const cur=has?window['pageAccount_'+page]:(selectedAccount||'');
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
  if(Object.prototype.hasOwnProperty.call(window,'pageAccount_'+page)) return window['pageAccount_'+page];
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
  $('nav').innerHTML = PAGES.map(([k,t,ic])=>`<button class="${k===current?'active':''}" onclick="go(${js(k)})"><span class="ic">${esc(ic)}</span><span>${esc(t)}</span></button>`).join('');
  const p = PAGES.find(x=>x[0]===current);
  $('title').textContent = p[1]; $('subtitle').textContent = p[3];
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
  const t=items.find(x=>x.status==='running')||items[0];
  if(!t){el.innerHTML='<h3>进度总览</h3><div class="empty">开始刷课或做作业后，这里实时显示进度与答题预览。</div>';return;}
  const vs=(t.videos||[]).filter(v=>v.pct<100&&Date.now()-(v.ts||0)<20000);
  const wp=t.workPreview;
  let h=`<div class="row spread"><h3 style="margin:0">进度总览</h3><span class="tag hi">${esc(t.status)}</span></div><div class="small muted" style="margin-top:6px">${esc(t.name||'')} ${esc(t.message||'')}</div>
    <div class="bar" style="margin:8px 0"><i style="width:${t.progress||0}%"></i></div><div class="small muted">${t.progress||0}%</div>`;
  if(vs.length) h+=`<div style="margin-top:10px"><div class="small muted">并发视频（${vs.length} 路）</div>${vs.map(v=>`<div style="margin:6px 0"><div class="small muted">${esc(v.name)} ${Math.round(v.pct||0)}% · ${v.played||0}s/${v.duration||0}s</div><div class="bar"><i style="width:${v.pct||0}%"></i></div></div>`).join('')}</div>`;
  if(wp){ const qs=(wp.questions||[]).slice(0,8); h+=`<div style="margin-top:10px;border-top:1px solid var(--stroke);padding-top:8px"><div class="small muted">答题预览：${esc(wp.title||'')} · ${esc(wp.phase||'')} (${wp.total||0}题)</div>${qs.map(q=>`<div style="margin:5px 0;padding:5px;background:var(--surface);border-radius:6px"><div class="small">${esc(q.title||'')}</div><div class="small muted">→ ${esc(q.answer||'待答')}</div></div>`).join('')}</div>`; }
  el.innerHTML=h;
}

/* ---------- 平台登录（所有账号卡片） ---------- */
let PLAT_STATUS=[];  // 验证结果缓存：每项 {slug,name,zhs,icve,chaoxing}
let CX_NICKNAMES={}; // slug -> 学习通账号昵称
async function loadNicknames(){
  for(const a of ACCOUNTS){
    try{ const d=await api('/api/login/nickname?slug='+encodeURIComponent(a.slug)); CX_NICKNAMES[a.slug]=d.nickname||''; }catch(e){}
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
      const nick=(key==='chaoxing'&&CX_NICKNAMES[a.slug])?` <span class="small muted">(${esc(CX_NICKNAMES[a.slug])})</span>`:'';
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
  m.innerHTML=esc(msg||'二维码已失效')+' <button class="btn sm" style="margin-left:8px" onclick="startQr(\''+plat+'\')">重新生成</button>';
  const img=$('lmQr'); if(img){ img.src=''; img.style.opacity='.35'; }
}
async function startQr(plat){
  const d=await post('/api/qrlogin/start',{slug:window._loginSlug,platform:plat});
  if(!d.id){ showQrRetry(plat,'二维码生成失败'); return; }
  if(d.qr){ const img=$('lmQr'); if(img){ img.src='data:image/png;base64,'+d.qr; img.style.opacity='1'; } }
  const lm=$('lmMsg'); if(lm) lm.textContent='正在生成二维码…';
  if(window._qrTimer) clearInterval(window._qrTimer);
  window._qrTimer=setInterval(async()=>{
    const st=await api('/api/login/poll?platform='+plat+'&id='+d.id);
    if(st.qr){ const img=$('lmQr'); if(img && (!img.src||img.style.opacity==='.35')){ img.src='data:image/png;base64,'+st.qr; img.style.opacity='1'; } }
    if(st.state==='success'){ clearInterval(window._qrTimer); toast('登录成功'); PLAT_STATUS=[]; loadNicknames(); setTimeout(()=>{closeLogin();refresh();},800); }
    else if(st.state==='need2fa'){ clearInterval(window._qrTimer); toast('需要双因子二次校验'); if(st.twoFactorUrl) window.open(st.twoFactorUrl,'_blank'); }
    else if(st.state==='failed'||st.state==='expired'){
      clearInterval(window._qrTimer);
      showQrRetry(plat, st.message||'二维码已过期');
    } else {
      const m=$('lmMsg'); if(m) m.textContent=st.message||st.state;
    }
  },1200);
}
function startCxQr(){ startQr('chaoxing'); }
async function doCxPwd(){
  const d=await post('/api/login/password',{slug:window._loginSlug,username:$('cxUser').value,password:$('cxPass').value});
  toast(d.message||''); if(d.ok){ PLAT_STATUS=[]; loadNicknames(); closeLogin(); refresh(); }
}
async function doIcveToken(){
  const d=await post('/api/login/icve/token',{slug:window._loginSlug,token:$('icveTok').value});
  toast(d.ok?'已保存':'失败：'+d.message); if(d.ok){ closeLogin(); refresh(); }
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
function renderCoursesLocal(){
  const undone=$('cUndone').checked;
  // 「只看未完成」只显示确有未完成任务点的课（total>0 且 done<total）；
  // 无视频任务(total=0)/已全部完成(done>=total)都不算未完成。
  const rows=undone ? COURSE_ROWS.filter(r=>r.total>0 && r.done<r.total) : COURSE_ROWS;
  $('cCount').textContent=`共 ${rows.length} / ${COURSE_ROWS.length} 门`;
  if(!rows.length){ $('cList').innerHTML='<div class="empty">没有课程</div>'; return; }
  $('cList').innerHTML=`<table><thead><tr><th>课程</th><th>平台</th><th style="width:180px">进度</th><th>状态</th><th></th></tr></thead><tbody>
    ${rows.map(r=>`<tr><td>${esc(r.name)}</td><td><span class="tag">${esc(r.platform_name||platLabel(r.platform))}</span></td>
    <td><div class="row"><div class="bar" style="flex:1"><i style="width:${Math.round(r.pct||0)}%"></i></div><span class="small muted">${r.done}/${r.total}</span></div></td>
    <td><span class="tag ${r.status&&r.status.includes('已完成')?'ok':''}">${esc(r.status)}</span></td>
    <td><button class="btn sm" onclick="queueBrush(${js(r.platform)},${js(r.key)},${js(r.name)})">刷课</button></td></tr>`).join('')}
  </tbody></table>`;
}
async function queueBrush(plat,key,name){
  const d=await post('/api/tasks/submit',{action:'brush',name:'刷课 '+name,platform:plat,keys:[key],account:pageAcc('courses')});
  toast(d.task_id?'已加入队列：'+d.task_id:'提交失败'); go('tasks');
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
  // 按课程分组
  const groups=Object.create(null);
  rows.forEach(r=>{ (groups[r.course]=groups[r.course]||[]).push(r); });
  $('hList').innerHTML=Object.entries(groups).map(([course,items])=>`
    <div style="margin-bottom:18px">
      <div class="row spread" style="padding:8px 0;border-bottom:2px solid var(--stroke)">
        <b>${esc(course)}</b><span class="small muted">${items.length} 项作业</span></div>
      <table><thead><tr><th>${items.some(r=>isHwSelectable(r))?'<input type="checkbox" aria-label="全选本课程可作答的作业" onchange="this.closest(\'table\').querySelectorAll(\'.hck\').forEach(c=>c.checked=this.checked)">':''}</th><th>作业</th><th>平台</th><th>状态</th></tr></thead><tbody>
        ${items.map(r=>`<tr><td>${isHwSelectable(r)?`<input type="checkbox" class="hck" aria-label="选择作业" value="${esc(r.key)}">`:''}</td><td>${esc(r.name)}${r.platform==='chaoxing'&&!isHwSelectable(r)?' <a href="https://i.chaoxing.com/" target="_blank" rel="noopener noreferrer">前往学习通手动作答</a>':r.platform==='icve'?' <span class="small muted">仅查看</span>':''}</td><td><span class="tag">${esc(r.platform_name||platLabel(r.platform))}</span></td><td><span class="tag ${r.state&&r.state.includes('未')?'warn':'ok'}">${esc(r.state)}</span></td></tr>`).join('')}
      </tbody></table>
    </div>`).join('')+(rows.some(r=>isHwSelectable(r))?'<div style="margin-top:14px"><button class="btn primary" onclick="doHomework()">提交选中的作业</button></div>':'');
}
async function doHomework(){
  const keys=[...document.querySelectorAll('.hck:checked')].map(c=>c.value);
  if(!keys.length){ toast('请先勾选作业'); return; }
  const items=HW_ROWS.filter(r=>keys.includes(r.key)).map(r=>({key:r.key,name:r.name,state:r.state,course:r.course,platform:r.platform||'',extra:r.extra||{}}));
  const d=await post('/api/tasks/submit',{action:'doHomework',name:'做作业 '+keys.length+' 项',keys,items,account:pageAcc('homework')});
  toast(d.task_id?'已加入队列':'提交失败'); go('tasks');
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
  if(!rows.length){ $('tList').innerHTML='<div class="empty">暂无任务，去课程或作业页提交</div>'; return; }
  $('tList').innerHTML=`<table><thead><tr><th>任务</th><th>类型</th><th>账号</th><th>进度</th><th>状态</th><th></th></tr></thead><tbody>
  ${rows.map(t=>`<tr><td>${esc(t.name)}</td><td><span class="tag">${esc(t.type||t.action||'-')}</span></td><td class="muted">${esc(t.account||'当前')}</td>
   <td><div class="row"><div class="bar" style="flex:1"><i style="width:${t.progress||0}%"></i></div><span class="small muted">${t.progress||0}%</span></div></td>
   <td><span class="tag ${t.status==='done'?'ok':t.status==='failed'?'err':t.status==='running'?'hi':''}">${esc(t.status)}</span><div class="small muted">${esc(t.message||'')}</div></td>
   <td>${['queued','running'].includes(t.status)?`<button class="btn sm danger" onclick="cancelTask(${js(t.id)})">取消</button>`:''}</td></tr>`).join('')}</tbody></table>`;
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
async function pageSettings(){
  $('content').innerHTML=`<div class="card"><div class="toolbar"><h3 style="margin:0">设置</h3><span class="spacer"></span><button class="btn sm" onclick="checkUpdate()">检查更新</button><button class="btn primary" onclick="saveCfg()">保存</button></div><div id="cfgList" class="empty">加载中…</div></div>`;
  const d=await api('/api/config'); const items=d.items||[];
  $('cfgList').innerHTML=items.map(f=>`<div class="row" style="padding:7px 0;border-bottom:1px solid var(--stroke)">
    <label style="min-width:190px">${esc(f.label)}${f.locked?' 🔒':''}</label>
    ${f.type==='bool'?`<input type="checkbox" data-k="${esc(f.key)}" data-s="${esc(f.section)}" ${f.value==='true'?'checked':''} ${f.locked?'disabled':''}>`
      :`<input data-k="${esc(f.key)}" data-s="${esc(f.section)}" value="${esc(f.value)}" style="flex:1;padding:7px" ${f.locked?'disabled':''}>`}
    </div>`).join('');
}
async function saveCfg(){
  const items=[...document.querySelectorAll('#cfgList [data-k]')].map(el=>({section:el.dataset.s,key:el.dataset.k,value:el.type==='checkbox'?(el.checked?'true':'false'):el.value}));
  const d=await post('/api/config/save',{items}); toast(d.ok?`已保存 ${d.count} 项`:'保存失败');
}
async function checkUpdate(){ const d=await api('/api/update/check'); if(!d.ok){toast('检查失败：'+(d.message||''));return;} if(d.hasUpdate){if(confirm(`发现新版本 ${d.latest}（当前 ${d.current}），打开下载页？`))window.open(d.url,'_blank');}else toast(`已是最新 ${d.current}`); }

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
