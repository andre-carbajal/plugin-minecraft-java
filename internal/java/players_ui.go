package java

// PlayersHTML renders the Minecraft Java server-scoped player and whitelist management UI.
// Styling matches NaviServer's native theme tokens (--bg-card, --border-color, --primary, etc.)
// injected by PluginScreen and mirrors the main-branch PlayersPanel & PlayerActionsModal layout.
// All dynamic DOM nodes use textContent/createElementNS (no innerHTML) under strict CSP.
var PlayersHTML = []byte(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Minecraft Java Players</title>
<style>
*,*::before,*::after{box-sizing:border-box}
html,body{margin:0;padding:0;background:var(--bg-card);color:var(--text-main)}
body{padding:16px;font:400 .9375rem/1.5 Inter,system-ui,-apple-system,sans-serif}
body.modal-open{min-height:480px}
[hidden]{display:none!important}
.panel{min-width:0;display:flex;flex-direction:column;gap:12px}
.panel-head{display:flex;align-items:center;justify-content:space-between;gap:10px}
.panel-title{margin:0;font-size:1.35rem;font-weight:700;letter-spacing:-.01em;color:var(--text-main)}
.online-count{font-size:.9rem;font-weight:500;color:var(--text-main)}
.controls{display:flex;flex-direction:column;gap:10px}
.search-box{display:flex;align-items:center;gap:8px;border-radius:10px;border:1px solid var(--border-color);background:var(--bg-input);padding:0 11px;color:var(--text-muted);transition:border-color .15s ease}
.search-box:focus-within{border-color:var(--primary)}
.search-box input{flex:1;min-width:0;min-height:auto;border:0!important;border-radius:0!important;background:transparent!important;padding:10px 0!important;color:var(--text-main);font-size:.9rem;outline:none!important;box-shadow:none!important}
.search-box input:focus-visible{outline:none!important}
.filters{display:flex;flex-wrap:wrap;gap:8px}
.filter-pill{min-height:auto;border-radius:999px;border:1px solid var(--border-color);background:var(--bg-elevated);padding:6px 13px;font-size:.82rem;font-weight:500;color:var(--text-muted);cursor:pointer;transition:border-color .15s ease,background-color .15s ease,color .15s ease}
.filter-pill:hover:not(:disabled){border-color:rgba(167,139,250,.45);background:rgba(167,139,250,.12);color:var(--text-main)}
.filter-pill.active{border-color:rgba(167,139,250,.5);background:rgba(167,139,250,.22);color:var(--text-main);font-weight:600}
:root[data-theme="light"] .filter-pill.active{border-color:rgba(79,70,229,.45);background:rgba(79,70,229,.12);color:#3730a3}
.list{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:10px}
.row{display:flex;align-items:center;gap:10px;border-radius:10px;border:1px solid var(--border-color);background:color-mix(in srgb,var(--text-main) 3%,transparent);padding:10px;transition:border-color .15s ease,background-color .15s ease}
.row.clickable:hover{border-color:rgba(167,139,250,.45);background:rgba(167,139,250,.1)}
.row-btn{flex:1;min-width:0;min-height:auto;display:flex;align-items:center;gap:10px;border:0!important;border-radius:0!important;background:transparent!important;padding:0!important;text-align:left;color:var(--text-main);cursor:pointer}
.row-btn:hover:not(:disabled){border:0!important;background:transparent!important}
.row-btn:disabled{cursor:default;opacity:1}
.avatar{width:28px;height:28px;border-radius:6px;border:1px solid var(--border-color);background:var(--bg-elevated);object-fit:cover;image-rendering:pixelated;flex-shrink:0}
.icon-box{width:28px;height:28px;border-radius:6px;border:1px solid var(--border-color);background:var(--bg-elevated);color:var(--text-muted);display:flex;align-items:center;justify-content:center;flex-shrink:0}
.row-meta{display:flex;flex-direction:column;gap:2px;min-width:0;flex:1}
.row-meta strong{font-size:.9rem;font-weight:600;color:var(--text-main);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.row-meta small{font-size:.72rem;color:var(--text-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pill{margin-left:auto;border-radius:999px;border:1px solid var(--border-color);background:var(--bg-elevated);padding:3px 9px;font-size:.7rem;font-weight:500;color:var(--text-muted);white-space:nowrap}
.pill.online{border-color:rgba(74,222,128,.35);background:rgba(74,222,128,.12);color:#4ade80}
:root[data-theme="light"] .pill.online{border-color:rgba(5,150,105,.35);background:rgba(16,185,129,.12);color:#047857}
.empty{padding:24px;text-align:center;font-size:.9rem;color:var(--text-muted)}
.wl-wrap{display:flex;flex-direction:column;gap:12px}
.wl-bar{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;border-radius:10px;border:1px solid var(--border-color);background:var(--bg-dark);padding:10px 12px}
.wl-status{display:flex;align-items:center;gap:8px;font-size:.875rem;font-weight:500;color:var(--text-main)}
.wl-status strong.enabled{color:#34d399}
:root[data-theme="light"] .wl-status strong.enabled{color:#047857}
.wl-status strong.disabled{color:var(--text-muted)}
.wl-form{display:flex;flex-direction:column;gap:8px}
.wl-form-row{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.wl-input{flex:1 1 220px;min-width:0;border-radius:10px!important;border:1px solid var(--border-input)!important;background:var(--bg-input)!important;padding:8px 12px!important;font-size:.875rem!important;color:var(--text-main)!important}
.wl-hint{margin:0;font-size:.75rem;color:var(--text-muted)}
.btn{min-height:auto;display:inline-flex;align-items:center;justify-content:center;gap:6px;border-radius:10px;border:1px solid var(--border-color);background:var(--bg-elevated);padding:8px 13px;font-size:.84rem;font-weight:500;color:var(--text-main);cursor:pointer;transition:background-color .15s ease,border-color .15s ease,opacity .15s ease}
.btn:hover:not(:disabled){background:var(--bg-elevated-hover);border-color:var(--text-muted)}
.btn-primary{border-color:var(--primary);background:var(--primary);color:#fff}
.btn-primary:hover:not(:disabled){border-color:var(--primary-hover);background:var(--primary-hover)}
.btn-secondary{border-color:var(--border-color);background:var(--bg-elevated);color:var(--text-main)}
.btn-secondary:hover:not(:disabled){background:var(--bg-elevated-hover);border-color:var(--text-muted)}
.btn-pardon{margin-left:auto;border-radius:8px;border:1px solid rgba(52,211,153,.35);background:rgba(52,211,153,.12);padding:6px 11px;font-size:.8rem;font-weight:500;color:var(--badge-emerald-text)}
.btn-pardon:hover:not(:disabled){border-color:rgba(52,211,153,.55);background:rgba(52,211,153,.2)}
.btn-danger-icon{border-radius:8px;border:1px solid rgba(248,113,113,.3);background:rgba(248,113,113,.1);padding:7px 9px;color:var(--badge-red-text)}
.btn-danger-icon:hover:not(:disabled){border-color:rgba(248,113,113,.5);background:rgba(248,113,113,.2)}
.btn-compact{padding:6px 12px;font-size:.78rem}
.notice{border-radius:10px;border:1px solid var(--border-color);padding:9px 12px;font-size:.82rem}
.notice.err{border-color:rgba(248,113,113,.4);background:rgba(248,113,113,.1);color:var(--badge-red-text)}
.notice.ok{border-color:rgba(52,211,153,.35);background:rgba(52,211,153,.1);color:var(--badge-emerald-text)}
.ro-note{margin:0;font-size:.82rem;color:var(--text-muted)}
.modal-backdrop{position:fixed;inset:0;background:rgba(0,0,0,.62);backdrop-filter:blur(2px);display:flex;align-items:center;justify-content:center;padding:16px;z-index:20}
.modal{width:100%;max-width:440px;border-radius:16px;border:1px solid var(--border-color);background:var(--bg-card);padding:20px;display:flex;flex-direction:column;gap:14px;box-shadow:0 20px 50px rgba(0,0,0,.45)}
.modal-head{display:flex;align-items:center;justify-content:space-between;gap:12px}
.modal-head h3{margin:0;font-size:1.05rem;font-weight:700;color:var(--text-main)}
.modal-close{min-height:auto;width:30px;height:30px;padding:0;border-radius:8px;border:1px solid transparent;background:transparent;color:var(--text-muted);display:flex;align-items:center;justify-content:center}
.modal-close:hover:not(:disabled){background:var(--bg-elevated);border-color:var(--border-color);color:var(--text-main)}
.modal-desc{margin:0;font-size:.875rem;color:var(--text-muted)}
.modal-actions{display:flex;flex-direction:column;gap:8px}
.action-btn{min-height:auto;width:100%;display:flex;align-items:center;justify-content:flex-start;gap:10px;border-radius:12px;border:1px solid var(--border-color);background:var(--bg-elevated);padding:10px 14px;font-size:.875rem;font-weight:500;color:var(--text-main);cursor:pointer;text-align:left}
.action-btn:hover:not(:disabled){border-color:rgba(100,108,255,.45);background:var(--bg-elevated-hover)}
.action-btn.warn{border-color:rgba(245,158,11,.3);background:rgba(245,158,11,.1);color:var(--badge-amber-text)}
.action-btn.warn:hover:not(:disabled){border-color:rgba(245,158,11,.5);background:rgba(245,158,11,.2)}
.action-btn.danger{border-color:rgba(239,68,68,.3);background:rgba(239,68,68,.1);color:var(--badge-red-text)}
.action-btn.danger:hover:not(:disabled){border-color:rgba(239,68,68,.5);background:rgba(239,68,68,.2)}
.confirm-box{border-radius:12px;border:1px solid rgba(239,68,68,.35);background:rgba(239,68,68,.08);padding:12px;display:flex;flex-direction:column;gap:10px;font-size:.82rem;color:var(--text-main)}
.confirm-btns{display:flex;justify-content:flex-end;gap:8px}
</style>
</head>
<body>
<div class="panel">
  <div class="panel-head">
    <h2 id="title" class="panel-title"></h2>
    <span id="onlineCounter" class="online-count"></span>
  </div>

  <div class="controls">
    <label class="search-box">
      <span id="searchIconSlot" style="display:flex;align-items:center"></span>
      <input id="searchInput" type="text" autocomplete="off">
    </label>
    <div id="filters" class="filters"></div>
  </div>

  <div id="statusBanner" class="notice" hidden></div>
  <div id="contentArea"></div>
  <p id="readonlyBanner" class="ro-note" hidden></p>
</div>

<div id="modalBackdrop" class="modal-backdrop" hidden>
  <div class="modal" role="dialog" aria-modal="true" aria-labelledby="modalTitle">
    <div class="modal-head">
      <h3 id="modalTitle"></h3>
      <button id="modalCloseBtn" class="modal-close" type="button"></button>
    </div>
    <p id="modalDesc" class="modal-desc"></p>
    <div class="modal-actions" id="modalActions"></div>
    <div id="deleteConfirmBox" class="confirm-box" hidden>
      <span id="deleteConfirmText"></span>
      <div class="confirm-btns">
        <button id="cancelDeleteBtn" type="button" class="btn btn-secondary btn-compact"></button>
        <button id="confirmDeleteBtn" type="button" class="btn btn-danger-icon btn-compact"></button>
      </div>
    </div>
  </div>
</div>

<script>
'use strict';
(function(){
const SVG_NS='http://www.w3.org/2000/svg';
const STEVE_SVG='data:image/svg+xml;utf8,'+encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" shape-rendering="crispEdges"><rect width="8" height="8" fill="#4f3524"/><rect x="0" y="2" width="8" height="6" fill="#d39e7a"/><rect x="1" y="4" width="1" height="1" fill="#fff"/><rect x="2" y="4" width="1" height="1" fill="#3b2f6c"/><rect x="5" y="4" width="1" height="1" fill="#3b2f6c"/><rect x="6" y="4" width="1" height="1" fill="#fff"/><rect x="3" y="5" width="2" height="1" fill="#a86d52"/><rect x="2" y="6" width="4" height="2" fill="#5e3a27"/><rect x="3" y="6" width="2" height="1" fill="#b4755d"/></svg>');

const ICONS={
  search:[['circle',{cx:'11',cy:'11',r:'8'}],['path',{d:'m21 21-4.3-4.3'}]],
  shieldCheck:[['path',{d:'M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z'}],['path',{d:'m9 12 2 2 4-4'}]],
  shield:[['path',{d:'M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z'}]],
  plus:[['path',{d:'M5 12h14'}],['path',{d:'M12 5v14'}]],
  trash:[['path',{d:'M3 6h18'}],['path',{d:'M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6'}],['path',{d:'M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2'}],['line',{x1:'10',x2:'10',y1:'11',y2:'17'}],['line',{x1:'14',x2:'14',y1:'11',y2:'17'}]],
  ban:[['circle',{cx:'12',cy:'12',r:'10'}],['path',{d:'m4.9 4.9 14.2 14.2'}]],
  globe:[['circle',{cx:'12',cy:'12',r:'10'}],['path',{d:'M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20'}],['path',{d:'M2 12h20'}]],
  userX:[['path',{d:'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2'}],['circle',{cx:'9',cy:'7',r:'4'}],['line',{x1:'17',x2:'22',y1:'8',y2:'13'}],['line',{x1:'22',x2:'17',y1:'8',y2:'13'}]],
  close:[['path',{d:'M18 6 6 18'}],['path',{d:'m6 6 12 12'}]]
};

function icon(name,size,color){
  const svg=document.createElementNS(SVG_NS,'svg');
  svg.setAttribute('width',String(size||16));
  svg.setAttribute('height',String(size||16));
  svg.setAttribute('viewBox','0 0 24 24');
  svg.setAttribute('fill','none');
  svg.setAttribute('stroke',color||'currentColor');
  svg.setAttribute('stroke-width','2');
  svg.setAttribute('stroke-linecap','round');
  svg.setAttribute('stroke-linejoin','round');
  svg.setAttribute('aria-hidden','true');
  svg.style.flexShrink='0';
  for(const [tag,attrs] of (ICONS[name]||[])){
    const node=document.createElementNS(SVG_NS,tag);
    for(const [k,v] of Object.entries(attrs))node.setAttribute(k,v);
    svg.appendChild(node);
  }
  return svg;
}

const I18N={
  en:{
    title:'Player Management',
    onlineSummary:'Online {online}/{max}',
    search:'Search players...',
    loading:'Loading players...',
    filterAll:'All',
    filterAdmins:'Admins',
    filterWhitelist:'Whitelist',
    filterBanned:'Banned',
    whitelistLabel:'Whitelist:',
    whitelistEnabled:'Enabled',
    whitelistDisabled:'Disabled',
    enableWhitelist:'Enable Whitelist',
    disableWhitelist:'Disable Whitelist',
    addPlayerPlaceholder:'Player username (e.g. Notch)',
    addPlayer:'Add Player',
    whitelistStoppedHint:'Start the server to add players to the whitelist (Minecraft resolves their official UUID automatically). You can still enable/disable the whitelist or remove players while stopped.',
    noPlayers:'No players found',
    noOperators:'No operators found',
    noWhitelist:'No whitelisted players',
    noBanned:'No banned entries',
    pardon:'Pardon',
    removeWhitelist:'Remove {name} from whitelist',
    onlineBadge:'Online',
    offlineBadge:'Offline',
    noUuid:'No UUID available',
    bannedPlayerFallback:'Banned player',
    bannedIpFallback:'Banned IP',
    readonlyBanner:'You can view players, but moderation actions require console permission.',
    modalTitle:'Player Actions',
    modalDescPrefix:'Select an action for ',
    close:'Close',
    kick:'Kick Player',
    offlineKickHint:'Player is offline, cannot be kicked.',
    makeOp:'Make Operator',
    removeOp:'Remove Operator',
    addWl:'Add to Whitelist',
    removeWl:'Remove from Whitelist',
    ban:'Ban Player',
    banIp:'Ban IP Address',
    deleteData:'Delete Player Data',
    deleteDataNoUuid:'Player UUID is required to delete playerdata.',
    deleteConfirm:'Delete {name} playerdata file from world/playerdata? This cannot be undone.',
    cancel:'Cancel',
    confirmDelete:'Delete',
    runningRequired:'Start the server to run console commands.',
    actionSuccess:'Command sent: {detail}',
    wlToggledOn:'Whitelist enabled.',
    wlToggledOff:'Whitelist disabled.',
    wlAdded:'Added {name} to whitelist.',
    wlRemoved:'Removed {name} from whitelist.',
    dataDeleted:'Deleted playerdata for {name}.'
  },
  es:{
    title:'Gestión de jugadores',
    onlineSummary:'En línea {online}/{max}',
    search:'Buscar jugadores...',
    loading:'Cargando jugadores...',
    filterAll:'Todos',
    filterAdmins:'Admins',
    filterWhitelist:'Lista blanca',
    filterBanned:'Baneados',
    whitelistLabel:'Lista blanca:',
    whitelistEnabled:'Activada',
    whitelistDisabled:'Desactivada',
    enableWhitelist:'Activar lista blanca',
    disableWhitelist:'Desactivar lista blanca',
    addPlayerPlaceholder:'Nombre del jugador (ej. Notch)',
    addPlayer:'Añadir jugador',
    whitelistStoppedHint:'Inicia el servidor para añadir jugadores a la lista blanca (Minecraft resuelve su UUID oficial automáticamente). Aún puedes activar/desactivar la lista blanca o quitar jugadores mientras está detenido.',
    noPlayers:'No se encontraron jugadores',
    noOperators:'No se encontraron operadores',
    noWhitelist:'No hay jugadores en la lista blanca',
    noBanned:'No hay registros baneados',
    pardon:'Indultar',
    removeWhitelist:'Quitar a {name} de la lista blanca',
    onlineBadge:'En línea',
    offlineBadge:'Desconectado',
    noUuid:'Sin UUID disponible',
    bannedPlayerFallback:'Jugador baneado',
    bannedIpFallback:'IP baneada',
    readonlyBanner:'Puedes ver los jugadores, pero las acciones requieren permiso de consola.',
    modalTitle:'Acciones de jugador',
    modalDescPrefix:'Selecciona una acción para ',
    close:'Cerrar',
    kick:'Expulsar jugador',
    offlineKickHint:'El jugador está desconectado, no se puede expulsar.',
    makeOp:'Hacer operador',
    removeOp:'Quitar operador',
    addWl:'Añadir a lista blanca',
    removeWl:'Quitar de lista blanca',
    ban:'Banear jugador',
    banIp:'Banear dirección IP',
    deleteData:'Eliminar datos del jugador',
    deleteDataNoUuid:'Se requiere el UUID del jugador para eliminar sus datos.',
    deleteConfirm:'¿Eliminar el archivo playerdata de {name}? Esta acción no se puede deshacer.',
    cancel:'Cancelar',
    confirmDelete:'Eliminar',
    runningRequired:'Inicia el servidor para ejecutar comandos en consola.',
    actionSuccess:'Comando enviado: {detail}',
    wlToggledOn:'Lista blanca activada.',
    wlToggledOff:'Lista blanca desactivada.',
    wlAdded:'{name} añadido a la lista blanca.',
    wlRemoved:'{name} quitado de la lista blanca.',
    dataDeleted:'Datos de {name} eliminados.'
  }
};

let locale='en';
let channel=null;
let seq=0;
let hostBusy=false;
let actionBusy=false;
let state=null;
let filter='all';
let search='';
let selectedPlayer=null;
let confirmDelete=false;
let notice={kind:'',text:''};
const pending=new Map();

function t(key,vars){
  const dict=I18N[locale]||I18N.en;
  let msg=dict[key]||I18N.en[key]||key;
  if(vars){
    for(const [k,v] of Object.entries(vars))msg=msg.replace('{'+k+'}',String(v));
  }
  return msg;
}

function el(tag,cls,text){
  const node=document.createElement(tag);
  if(cls)node.className=cls;
  if(text!==undefined)node.textContent=text;
  return node;
}

function rpc(method,params){
  if(!channel)return Promise.reject(new Error('Bridge not connected'));
  const id=String(++seq);
  return new Promise((resolve,reject)=>{
    const timer=setTimeout(()=>{const p=pending.get(id);if(p){pending.delete(id);p.reject(new Error('Request timed out'));}},30000);
    pending.set(id,{resolve,reject,timer});
    channel.postMessage({type:'naviserver:rpc',id,method,params:params||{}});
  });
}

function showNotice(kind,text){
  notice={kind,text};
  renderNotice();
}

function renderNotice(){
  const b=document.getElementById('statusBanner');
  if(!notice.text){b.hidden=true;b.textContent='';return;}
  b.hidden=false;
  b.className='notice'+(notice.kind==='err'?' err':notice.kind==='ok'?' ok':'');
  b.textContent=notice.text;
}

function normalizePlayerLists(){
  if(!state)return {online:[],ops:[],wl:[],banned:[],allOnline:0,allOps:0,allWl:0,allBanned:0,opNames:new Set(),opUuids:new Set(),wlNames:new Set(),wlUuids:new Set()};
  const onlineRaw=Array.isArray(state.online)?state.online:[];
  const opsRaw=Array.isArray(state.operators)?state.operators:[];
  const wlRaw=Array.isArray(state.whitelist)?state.whitelist:[];
  const bpRaw=Array.isArray(state.bannedPlayers)?state.bannedPlayers:[];
  const biRaw=Array.isArray(state.bannedIps)?state.bannedIps:[];

  const onlineNames=new Set(onlineRaw.map(p=>(p.name||'').toLowerCase()).filter(Boolean));
  const onlineUuids=new Set(onlineRaw.map(p=>(p.id||'').toLowerCase()).filter(Boolean));
  const isOnline=(name,uuid)=>Boolean((name&&onlineNames.has(name.toLowerCase()))||(uuid&&onlineUuids.has(uuid.toLowerCase())));

  const opNames=new Set(opsRaw.map(o=>(o.name||'').toLowerCase()).filter(Boolean));
  const opUuids=new Set(opsRaw.map(o=>(o.uuid||'').toLowerCase()).filter(Boolean));
  const wlNames=new Set(wlRaw.map(w=>(w.name||'').toLowerCase()).filter(Boolean));
  const wlUuids=new Set(wlRaw.map(w=>(w.uuid||'').toLowerCase()).filter(Boolean));

  const q=search.trim().toLowerCase();
  const match=(a,b,c)=>!q||(a||'').toLowerCase().includes(q)||(b||'').toLowerCase().includes(q)||(c||'').toLowerCase().includes(q);
  const sortOnline=(a,b)=>a.isOnline!==b.isOnline?(a.isOnline?-1:1):a.name.localeCompare(b.name);

  const online=onlineRaw.map(p=>({name:p.name||p.id||'Player',uuid:p.id||'',isOnline:true})).filter(p=>match(p.name,p.uuid)).sort(sortOnline);
  const ops=opsRaw.map((o,i)=>({name:o.name||o.uuid||('Operator '+(i+1)),uuid:o.uuid||'',isOnline:isOnline(o.name,o.uuid)})).filter(p=>match(p.name,p.uuid)).sort(sortOnline);
  const wl=wlRaw.map((w,i)=>({name:w.name||w.uuid||('Player '+(i+1)),uuid:w.uuid||'',isOnline:isOnline(w.name,w.uuid)})).filter(p=>match(p.name,w.uuid)).sort(sortOnline);

  const banned=[
    ...bpRaw.map(b=>({kind:'player',label:b.name||b.uuid||t('bannedPlayerFallback'),uuid:b.uuid||'',detail:b.uuid||b.reason||b.source||t('bannedPlayerFallback')})),
    ...biRaw.map(b=>({kind:'ip',label:b.ip||t('bannedIpFallback'),uuid:'',detail:b.reason||b.source||t('bannedIpFallback')}))
  ].filter(b=>match(b.label,b.uuid,b.detail));

  return {online,ops,wl,banned,allOnline:onlineRaw.length,allOps:opsRaw.length,allWl:wlRaw.length,allBanned:bpRaw.length+biRaw.length,opNames,opUuids,wlNames,wlUuids};
}

function avatarSrc(player){
  const avatars=(state&&state.avatars)||{};
  const key=((player.uuid||player.name)||'').toLowerCase();
  return avatars[key]||STEVE_SVG;
}

function makePlayerRow(player,lists,isOperatorList){
  const canMod=Boolean(state&&state.canModerate);
  const li=el('li','row'+(canMod?' clickable':''));
  const btn=el('button','row-btn');
  btn.type='button';
  btn.disabled=!canMod;

  const img=el('img','avatar');
  img.alt=player.name+' avatar';
  img.src=avatarSrc(player);
  img.addEventListener('error',()=>{if(img.src!==STEVE_SVG)img.src=STEVE_SVG;});

  const meta=el('div','row-meta');
  meta.appendChild(el('strong','',player.name));
  meta.appendChild(el('small','',player.uuid||t('noUuid')));

  const badge=el('span','pill '+(player.isOnline?'online':''),player.isOnline?t('onlineBadge'):t('offlineBadge'));

  btn.append(img,meta,badge);
  btn.addEventListener('click',()=>openPlayerModal(player,lists,isOperatorList));
  li.appendChild(btn);
  return li;
}

function renderPlayerList(items,emptyText,lists,isOperatorList){
  if(!items.length)return el('div','empty',emptyText);
  const ul=el('ul','list');
  for(const item of items)ul.appendChild(makePlayerRow(item,lists,isOperatorList));
  return ul;
}

function renderWhitelistSection(lists){
  const wrap=el('div','wl-wrap');
  const canMod=Boolean(state&&state.canModerate);
  const running=Boolean(state&&state.running);
  const enabled=Boolean(state&&state.whitelistEnabled);

  const bar=el('div','wl-bar');
  const st=el('div','wl-status');
  st.appendChild(icon('shieldCheck',16,enabled?'#34d399':'var(--text-muted)'));
  const lbl=el('span','',t('whitelistLabel')+' ');
  lbl.appendChild(el('strong',enabled?'enabled':'disabled',enabled?t('whitelistEnabled'):t('whitelistDisabled')));
  st.appendChild(lbl);
  bar.appendChild(st);

  if(canMod){
    const toggle=el('button','btn btn-compact '+(enabled?'btn-secondary':'btn-primary'),enabled?t('disableWhitelist'):t('enableWhitelist'));
    toggle.type='button';
    toggle.disabled=hostBusy||actionBusy;
    toggle.addEventListener('click',async()=>{
      await runMutation(async()=>{
        await rpc('players.whitelist.toggle',{enabled:!enabled});
        showNotice('ok',!enabled?t('wlToggledOn'):t('wlToggledOff'));
      });
    });
    bar.appendChild(toggle);
  }
  wrap.appendChild(bar);

  if(canMod){
    const form=el('form','wl-form');
    const row=el('div','wl-form-row');
    const input=el('input','wl-input');
    input.type='text';
    input.maxLength=16;
    input.placeholder=t('addPlayerPlaceholder');
    input.disabled=hostBusy||actionBusy||!running;

    const addBtn=el('button','btn btn-primary');
    addBtn.type='submit';
    addBtn.disabled=hostBusy||actionBusy||!running;
    addBtn.append(icon('plus',14),document.createTextNode(t('addPlayer')));

    form.addEventListener('submit',async(e)=>{
      e.preventDefault();
      const name=input.value.trim();
      if(!name)return;
      await runMutation(async()=>{
        await rpc('players.whitelist.add',{name});
        input.value='';
        showNotice('ok',t('wlAdded',{name}));
      });
    });
    row.append(input,addBtn);
    form.appendChild(row);
    if(!running)form.appendChild(el('p','wl-hint',t('whitelistStoppedHint')));
    wrap.appendChild(form);
  }

  if(!lists.wl.length){
    wrap.appendChild(el('div','empty',t('noWhitelist')));
    return wrap;
  }

  const ul=el('ul','list');
  for(const item of lists.wl){
    const li=el('li','row');
    const img=el('img','avatar');
    img.alt=item.name+' avatar';
    img.src=avatarSrc(item);
    img.addEventListener('error',()=>{if(img.src!==STEVE_SVG)img.src=STEVE_SVG;});

    const meta=el('div','row-meta');
    meta.appendChild(el('strong','',item.name));
    meta.appendChild(el('small','',item.uuid||t('noUuid')));

    const badge=el('span','pill '+(item.isOnline?'online':''),item.isOnline?t('onlineBadge'):t('offlineBadge'));
    li.append(img,meta,badge);

    if(canMod){
      const rem=el('button','btn btn-danger-icon btn-compact');
      rem.type='button';
      rem.setAttribute('aria-label',t('removeWhitelist',{name:item.name}));
      rem.title=t('removeWhitelist',{name:item.name});
      rem.disabled=hostBusy||actionBusy;
      rem.appendChild(icon('trash',14));
      rem.addEventListener('click',async()=>{
        await runMutation(async()=>{
          await rpc('players.whitelist.remove',{name:item.name,uuid:item.uuid});
          showNotice('ok',t('wlRemoved',{name:item.name}));
        });
      });
      li.appendChild(rem);
    }
    ul.appendChild(li);
  }
  wrap.appendChild(ul);
  return wrap;
}

function renderBannedList(items){
  if(!items.length)return el('div','empty',t('noBanned'));
  const canMod=Boolean(state&&state.canModerate);
  const running=Boolean(state&&state.running);
  const ul=el('ul','list');
  for(const b of items){
    const li=el('li','row');
    const ibox=el('div','icon-box');
    ibox.appendChild(icon(b.kind==='player'?'ban':'globe',16));
    const meta=el('div','row-meta');
    meta.appendChild(el('strong','',b.label));
    meta.appendChild(el('small','',b.detail));
    const btn=el('button','btn btn-pardon',t('pardon'));
    btn.type='button';
    btn.disabled=!canMod||hostBusy||actionBusy||!running;
    if(!running)btn.title=t('runningRequired');
    btn.addEventListener('click',async()=>{
      await runMutation(async()=>{
        await rpc('players.pardon',{kind:b.kind,target:b.label});
        showNotice('ok',t('actionSuccess',{detail:'pardon '+b.label}));
      });
    });
    li.append(ibox,meta,btn);
    ul.appendChild(li);
  }
  return ul;
}

function openPlayerModal(player,lists,isOperatorList){
  const inSet=(names,uuids)=>Boolean((player.name&&names.has(player.name.toLowerCase()))||(player.uuid&&uuids.has(player.uuid.toLowerCase())));
  selectedPlayer={
    name:player.name,
    uuid:player.uuid||'',
    isOnline:player.isOnline,
    isOperator:isOperatorList||inSet(lists.opNames,lists.opUuids),
    isWhitelisted:inSet(lists.wlNames,lists.wlUuids)
  };
  confirmDelete=false;
  renderModal();
}

function closeModal(){
  selectedPlayer=null;
  confirmDelete=false;
  document.body.classList.remove('modal-open');
  document.getElementById('modalBackdrop').hidden=true;
}

function renderModal(){
  const backdrop=document.getElementById('modalBackdrop');
  if(!selectedPlayer){
    document.body.classList.remove('modal-open');
    backdrop.hidden=true;
    return;
  }
  document.body.classList.add('modal-open');
  backdrop.hidden=false;

  document.getElementById('modalTitle').textContent=t('modalTitle');
  const closeBtn=document.getElementById('modalCloseBtn');
  closeBtn.replaceChildren(icon('close',16));
  closeBtn.setAttribute('aria-label',t('close'));

  const desc=document.getElementById('modalDesc');
  desc.replaceChildren(
    document.createTextNode(t('modalDescPrefix')),
    el('strong','',selectedPlayer.name),
    document.createTextNode('.')
  );

  const box=document.getElementById('modalActions');
  box.replaceChildren();
  const running=Boolean(state&&state.running);
  const disabled=hostBusy||actionBusy;

  const addCmdBtn=(cls,iconName,iconColor,label,action,needOnline)=>{
    const btn=el('button','action-btn'+(cls?' '+cls:''));
    btn.type='button';
    btn.disabled=disabled||!running||(needOnline&&!selectedPlayer.isOnline);
    if(!running)btn.title=t('runningRequired');
    else if(needOnline&&!selectedPlayer.isOnline)btn.title=t('offlineKickHint');
    btn.append(icon(iconName,16,iconColor),document.createTextNode(label));
    btn.addEventListener('click',async()=>{
      const target=selectedPlayer.name;
      closeModal();
      await runMutation(async()=>{
        await rpc('players.command',{action,target});
        showNotice('ok',t('actionSuccess',{detail:action+' '+target}));
      });
    });
    box.appendChild(btn);
  };

  addCmdBtn('','userX','var(--text-muted)',t('kick'),'kick',true);
  addCmdBtn('','shield','var(--primary)',selectedPlayer.isOperator?t('removeOp'):t('makeOp'),selectedPlayer.isOperator?'deop':'op',false);
  addCmdBtn('','shieldCheck','#34d399',selectedPlayer.isWhitelisted?t('removeWl'):t('addWl'),selectedPlayer.isWhitelisted?'whitelist-remove':'whitelist-add',false);
  addCmdBtn('warn','ban','',t('ban'),'ban',false);
  addCmdBtn('warn','globe','',t('banIp'),'ban-ip',false);

  const delBtn=el('button','action-btn danger');
  delBtn.type='button';
  delBtn.disabled=disabled||!selectedPlayer.uuid;
  if(!selectedPlayer.uuid)delBtn.title=t('deleteDataNoUuid');
  delBtn.append(icon('trash',16),document.createTextNode(t('deleteData')));
  delBtn.addEventListener('click',()=>{confirmDelete=true;renderModal();});
  box.appendChild(delBtn);

  const cbox=document.getElementById('deleteConfirmBox');
  cbox.hidden=!confirmDelete;
  if(confirmDelete){
    document.getElementById('deleteConfirmText').textContent=t('deleteConfirm',{name:selectedPlayer.name});
    const cancel=document.getElementById('cancelDeleteBtn');
    const confirm=document.getElementById('confirmDeleteBtn');
    cancel.textContent=t('cancel');
    confirm.textContent=t('confirmDelete');
    cancel.disabled=disabled;
    confirm.disabled=disabled;
  }
}

function render(){
  document.documentElement.lang=locale;
  document.getElementById('title').textContent=t('title');
  document.getElementById('searchInput').placeholder=t('search');
  document.getElementById('onlineCounter').textContent=state?t('onlineSummary',{online:state.onlinePlayers,max:state.maxPlayers}):'';
  renderNotice();

  const ro=document.getElementById('readonlyBanner');
  ro.hidden=!state||state.canModerate;
  if(state&&!state.canModerate)ro.textContent=t('readonlyBanner');

  const lists=normalizePlayerLists();
  const filterBar=document.getElementById('filters');
  filterBar.replaceChildren();
  const tabs=[
    ['all',t('filterAll')+' ('+lists.allOnline+')'],
    ['admins',t('filterAdmins')+' ('+lists.allOps+')'],
    ['whitelist',t('filterWhitelist')+' ('+lists.allWl+')'],
    ['banned',t('filterBanned')+' ('+lists.allBanned+')']
  ];
  for(const [id,label] of tabs){
    const btn=el('button','filter-pill'+(filter===id?' active':''),label);
    btn.type='button';
    btn.addEventListener('click',()=>{filter=id;render();});
    filterBar.appendChild(btn);
  }

  const content=document.getElementById('contentArea');
  content.replaceChildren();
  if(!state){
    content.appendChild(el('div','empty',t('loading')));
    return;
  }

  if(filter==='all'){
    content.appendChild(renderPlayerList(lists.online,t('noPlayers'),lists,false));
  }else if(filter==='admins'){
    content.appendChild(renderPlayerList(lists.ops,t('noOperators'),lists,true));
  }else if(filter==='whitelist'){
    content.appendChild(renderWhitelistSection(lists));
  }else if(filter==='banned'){
    content.appendChild(renderBannedList(lists.banned));
  }
  renderModal();
}

async function refreshState(){
  try{
    state=await rpc('players.state');
    render();
  }catch(err){
    showNotice('err',(err&&err.message)||'Failed to load players');
    render();
  }
}

async function runMutation(fn){
  actionBusy=true;
  render();
  try{
    await fn();
    setTimeout(()=>{void refreshState();},600);
    await refreshState();
  }catch(err){
    showNotice('err',(err&&err.message)||'Operation failed');
  }finally{
    actionBusy=false;
    render();
  }
}

document.getElementById('searchIconSlot').appendChild(icon('search',16));
document.getElementById('searchInput').addEventListener('input',e=>{search=e.target.value;render();});
document.getElementById('modalCloseBtn').addEventListener('click',closeModal);
document.getElementById('modalBackdrop').addEventListener('click',e=>{if(e.target.id==='modalBackdrop')closeModal();});
document.getElementById('cancelDeleteBtn').addEventListener('click',()=>{confirmDelete=false;renderModal();});
document.getElementById('confirmDeleteBtn').addEventListener('click',async()=>{
  if(!selectedPlayer||!selectedPlayer.uuid)return;
  const target=selectedPlayer;
  closeModal();
  await runMutation(async()=>{
    await rpc('players.delete-data',{uuid:target.uuid});
    showNotice('ok',t('dataDeleted',{name:target.name}));
  });
});

window.addEventListener('message',event=>{
  if(event.source!==parent||!event.data||event.data.type!=='naviserver:init'||!event.ports[0]||channel)return;
  channel=event.ports[0];
  if(event.data.locale==='es'||event.data.locale==='en')locale=event.data.locale;
  channel.onmessage=({data})=>{
    if(!data)return;
    if(data.type==='naviserver:busy'){hostBusy=!!data.busy;render();return;}
    if(data.type==='naviserver:locale'){if(data.locale==='es'||data.locale==='en'){locale=data.locale;render();}return;}
    const p=pending.get(String(data.id));
    if(!p)return;
    pending.delete(String(data.id));
    clearTimeout(p.timer);
    if(data.error)p.reject(new Error(typeof data.error==='string'?data.error:data.error.message));
    else p.resolve(data.result);
  };
  channel.start();
  channel.postMessage({type:'naviserver:ready'});
  render();
  void refreshState();
  setInterval(()=>{void refreshState();},8000);
});

render();
})();
</script>
</body>
</html>
`)
