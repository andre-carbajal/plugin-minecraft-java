package java

// PlayersHTML renders the Minecraft Java server-scoped player and whitelist management UI.
// All dynamic DOM nodes use textContent (no raw HTML interpolation) so it remains safe under
// NaviServer's strict sandboxed iframe CSP ("default-src 'none'; img-src data:; connect-src 'none'").
var PlayersHTML = []byte(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Minecraft Java Players</title>
<style>
*,*::before,*::after{box-sizing:border-box}
body{margin:0;padding:0;display:flex;flex-direction:column;gap:14px}
[hidden]{display:none!important}
.card{border:1px solid var(--border);border-radius:14px;background:var(--bg-card);padding:16px;display:flex;flex-direction:column;gap:12px}
.head-row{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px}
.head-copy h2{margin:0 0 4px;font-size:1.1rem;font-weight:700;color:var(--text-main)}
.head-copy p{margin:0;font-size:.82rem;color:var(--text-muted)}
.search-wrap{position:relative;min-width:220px;flex:1 1 240px;max-width:340px}
.search-wrap input{width:100%}
.filters{display:flex;flex-wrap:wrap;gap:8px}
.filter-btn{border-radius:999px;padding:6px 12px;font-size:.8rem;display:inline-flex;align-items:center;gap:6px;background:transparent}
.filter-btn.active{background:color-mix(in srgb,var(--primary) 16%,transparent);border-color:color-mix(in srgb,var(--primary) 50%,transparent);color:var(--text-main)}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:14px}
.section-head{display:flex;align-items:center;justify-content:space-between;gap:8px}
.section-head h3{margin:0;font-size:.95rem;font-weight:600;color:var(--text-main)}
.badge{display:inline-flex;align-items:center;border-radius:999px;border:1px solid var(--border);padding:2px 9px;font-size:.72rem;font-weight:600;color:var(--text-muted);background:color-mix(in srgb,var(--text-main) 4%,transparent)}
.badge.ok{border-color:rgba(74,222,128,.35);background:rgba(74,222,128,.12);color:#4ade80}
.badge.warn{border-color:rgba(245,158,11,.35);background:rgba(245,158,11,.12);color:#fbbf24}
.badge.danger{border-color:rgba(248,113,113,.35);background:rgba(248,113,113,.12);color:#f87171}
.list{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:8px}
.row{display:flex;align-items:center;gap:10px;border:1px solid var(--border);border-radius:10px;background:color-mix(in srgb,var(--text-main) 3%,transparent);padding:9px 10px}
.row.clickable:hover{border-color:color-mix(in srgb,var(--primary) 45%,transparent);background:color-mix(in srgb,var(--primary) 10%,transparent)}
.row-btn{flex:1;min-width:0;display:flex;align-items:center;gap:10px;border:0;background:transparent;padding:0;text-align:left;color:var(--text-main);cursor:pointer}
.row-btn:disabled{cursor:default;opacity:1}
.row-meta{display:flex;flex-direction:column;gap:2px;min-width:0;flex:1}
.row-meta strong{font-size:.88rem;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.row-meta small{font-size:.72rem;color:var(--text-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.avatar{width:32px;height:32px;border-radius:8px;flex-shrink:0;background:var(--bg-elevated);border:1px solid var(--border);object-fit:cover;image-rendering:pixelated}
.empty{padding:18px;text-align:center;font-size:.82rem;color:var(--text-muted)}
.wl-bar{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;border:1px solid var(--border);border-radius:10px;background:var(--bg-dark);padding:10px 12px}
.wl-state{display:flex;align-items:center;gap:8px;font-size:.84rem}
.wl-form{display:flex;flex-wrap:wrap;gap:8px}
.wl-form input{flex:1 1 200px}
.banner{border:1px solid var(--border);border-radius:10px;padding:10px 12px;font-size:.8rem;color:var(--text-muted);background:color-mix(in srgb,var(--text-main) 4%,transparent)}
.banner.err{border-color:rgba(248,113,113,.4);background:rgba(248,113,113,.1);color:#fca5a5}
.banner.ok{border-color:rgba(74,222,128,.35);background:rgba(74,222,128,.1);color:#86efac}
.btn-danger{border-color:rgba(248,113,113,.35);background:rgba(248,113,113,.1);color:#f87171}
.btn-warn{border-color:rgba(245,158,11,.35);background:rgba(245,158,11,.12);color:#fbbf24}
.btn-primary{border-color:color-mix(in srgb,var(--primary) 50%,transparent);background:color-mix(in srgb,var(--primary) 18%,transparent)}
.modal-backdrop{position:fixed;inset:0;background:rgba(0,0,0,.62);display:flex;align-items:center;justify-content:center;padding:16px;z-index:20}
.modal{width:100%;max-width:420px;border:1px solid var(--border);border-radius:14px;background:var(--bg-card);padding:18px;display:flex;flex-direction:column;gap:12px;box-shadow:0 18px 40px rgba(0,0,0,.45)}
.modal-head{display:flex;align-items:center;justify-content:space-between;gap:8px}
.modal-head h3{margin:0;font-size:1rem}
.modal-actions{display:flex;flex-direction:column;gap:8px}
.modal-actions button{width:100%;text-align:left;justify-content:flex-start;display:flex;align-items:center;gap:8px;padding:9px 12px}
.confirm-box{border:1px solid rgba(248,113,113,.35);border-radius:10px;background:rgba(248,113,113,.08);padding:10px;display:flex;flex-direction:column;gap:8px;font-size:.82rem}
.confirm-btns{display:flex;gap:8px;justify-content:flex-end}
</style>
</head>
<body>
<div id="app">
  <section class="card">
    <div class="head-row">
      <div class="head-copy">
        <h2 id="title"></h2>
        <p id="subtitle"></p>
      </div>
      <div style="display:flex;flex-wrap:wrap;gap:8px;align-items:center;flex:1 1 260px;justify-content:flex-end">
        <div class="search-wrap">
          <input id="searchInput" type="search" autocomplete="off">
        </div>
        <button id="refreshBtn" type="button"></button>
      </div>
    </div>
    <div class="filters" id="filters"></div>
    <div id="statusBanner" class="banner" hidden></div>
    <div id="readonlyBanner" class="banner" hidden></div>
  </section>

  <section id="contentArea"></section>
</div>

<div id="modalBackdrop" class="modal-backdrop" hidden>
  <div class="modal" role="dialog" aria-modal="true" aria-labelledby="modalTitle">
    <div class="modal-head">
      <h3 id="modalTitle"></h3>
      <button id="modalCloseBtn" type="button"></button>
    </div>
    <p id="modalDesc" style="margin:0;font-size:.84rem;color:var(--text-muted)"></p>
    <div class="modal-actions" id="modalActions"></div>
    <div id="deleteConfirmBox" class="confirm-box" hidden>
      <span id="deleteConfirmText"></span>
      <div class="confirm-btns">
        <button id="cancelDeleteBtn" type="button"></button>
        <button id="confirmDeleteBtn" type="button" class="btn-danger"></button>
      </div>
    </div>
  </div>
</div>

<script>
'use strict';
(function(){
const STEVE_SVG='data:image/svg+xml;utf8,'+encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" shape-rendering="crispEdges"><rect width="8" height="8" fill="#4f3524"/><rect x="0" y="2" width="8" height="6" fill="#d39e7a"/><rect x="1" y="4" width="1" height="1" fill="#fff"/><rect x="2" y="4" width="1" height="1" fill="#3b2f6c"/><rect x="5" y="4" width="1" height="1" fill="#3b2f6c"/><rect x="6" y="4" width="1" height="1" fill="#fff"/><rect x="3" y="5" width="2" height="1" fill="#a86d52"/><rect x="2" y="6" width="4" height="2" fill="#5e3a27"/><rect x="3" y="6" width="2" height="1" fill="#b4755d"/></svg>');

const I18N={
  en:{
    title:'Player Management',
    subtitle:'View online players, operators, whitelist access, and moderation lists.',
    search:'Search players...',
    refresh:'Refresh',
    loading:'Loading players...',
    filterAll:'All',
    filterAdmins:'Admins',
    filterWhitelist:'Whitelist',
    filterBanned:'Banned',
    onlinePlayers:'Online Players',
    operators:'Operators',
    whitelistTitle:'Whitelist',
    whitelistEnabled:'Enabled',
    whitelistDisabled:'Disabled',
    enableWhitelist:'Enable Whitelist',
    disableWhitelist:'Disable Whitelist',
    addPlayerPlaceholder:'Player username (e.g. Notch)',
    addPlayer:'Add Player',
    whitelistStoppedHint:'Start the server to add players to the whitelist (Minecraft resolves player UUIDs while running). You can still enable/disable the whitelist or remove players while stopped.',
    noOnline:'No players online',
    noOperators:'No operators configured',
    noWhitelist:'No whitelisted players',
    bannedPlayers:'Banned Players',
    noBannedPlayers:'No banned players',
    bannedIPs:'Banned IPs',
    noBannedIPs:'No banned IP addresses',
    pardon:'Pardon',
    removeWhitelist:'Remove from whitelist',
    onlineBadge:'Online',
    offlineBadge:'Offline',
    noUuid:'No UUID available',
    noReason:'No reason recorded',
    readonlyBanner:'You can view players, but moderation actions require console write permission.',
    modalTitle:'Player Actions',
    modalDesc:'Select an action for {name}.',
    close:'Close',
    kick:'Kick Player',
    offlineKickHint:'Player is offline and cannot be kicked.',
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
    runningRequired:'Start the server to run player moderation commands.',
    actionSuccess:'Command sent: {detail}',
    wlToggledOn:'Whitelist enabled.',
    wlToggledOff:'Whitelist disabled.',
    wlAdded:'Added {name} to whitelist.',
    wlRemoved:'Removed {name} from whitelist.',
    dataDeleted:'Deleted playerdata for {name}.'
  },
  es:{
    title:'Gestión de jugadores',
    subtitle:'Consulta jugadores conectados, operadores, lista blanca y baneos.',
    search:'Buscar jugadores...',
    refresh:'Actualizar',
    loading:'Cargando jugadores...',
    filterAll:'Todos',
    filterAdmins:'Administradores',
    filterWhitelist:'Lista blanca',
    filterBanned:'Baneados',
    onlinePlayers:'Jugadores en línea',
    operators:'Operadores',
    whitelistTitle:'Lista blanca',
    whitelistEnabled:'Activada',
    whitelistDisabled:'Desactivada',
    enableWhitelist:'Activar lista blanca',
    disableWhitelist:'Desactivar lista blanca',
    addPlayerPlaceholder:'Usuario de Minecraft (ej. Notch)',
    addPlayer:'Añadir jugador',
    whitelistStoppedHint:'Inicia el servidor para añadir jugadores a la lista blanca (Minecraft resuelve los UUID en ejecución). Puedes activar/desactivar la lista blanca o quitar jugadores con el servidor detenido.',
    noOnline:'No hay jugadores en línea',
    noOperators:'No hay operadores configurados',
    noWhitelist:'No hay jugadores en la lista blanca',
    bannedPlayers:'Jugadores baneados',
    noBannedPlayers:'No hay jugadores baneados',
    bannedIPs:'IPs baneadas',
    noBannedIPs:'No hay direcciones IP baneadas',
    pardon:'Indultar',
    removeWhitelist:'Quitar de lista blanca',
    onlineBadge:'En línea',
    offlineBadge:'Desconectado',
    noUuid:'Sin UUID disponible',
    noReason:'Sin motivo registrado',
    readonlyBanner:'Puedes ver los jugadores, pero las acciones requieren permiso de escritura en consola.',
    modalTitle:'Acciones de jugador',
    modalDesc:'Selecciona una acción para {name}.',
    close:'Cerrar',
    kick:'Expulsar jugador',
    offlineKickHint:'El jugador está desconectado.',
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
    runningRequired:'Inicia el servidor para ejecutar comandos sobre jugadores.',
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
  b.className='banner'+(notice.kind==='err'?' err':notice.kind==='ok'?' ok':'');
  b.textContent=notice.text;
}

function normalizePlayerLists(){
  if(!state)return {online:[],ops:[],wl:[],banned:[],opNames:new Set(),opUuids:new Set(),wlNames:new Set(),wlUuids:new Set()};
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
  const wl=wlRaw.map((w,i)=>({name:w.name||w.uuid||('Player '+(i+1)),uuid:w.uuid||'',isOnline:isOnline(w.name,w.uuid)})).filter(p=>match(p.name,p.uuid)).sort(sortOnline);

  const banned=[
    ...bpRaw.map(b=>({kind:'player',label:b.name||b.uuid||'Unknown',uuid:b.uuid||'',detail:b.reason||t('noReason')})),
    ...biRaw.map(b=>({kind:'ip',label:b.ip||'Unknown IP',uuid:'',detail:b.reason||t('noReason')}))
  ].filter(b=>match(b.label,b.uuid,b.detail));

  return {online,ops,wl,banned,allOnline:onlineRaw.length,allOps:opsRaw.length,allWl:wlRaw.length,allBanned:bpRaw.length+biRaw.length,opNames,opUuids,wlNames,wlUuids};
}

function avatarSrc(player){
  const avatars=(state&&state.avatars)||{};
  const key=((player.uuid||player.name)||'').toLowerCase();
  return avatars[key]||STEVE_SVG;
}

function makePlayerRow(player,lists,isOperatorCard){
  const li=el('li','row'+((state&&state.canModerate)?' clickable':''));
  const btn=el('button','row-btn');
  btn.type='button';
  btn.disabled=!(state&&state.canModerate);

  const img=el('img','avatar');
  img.alt=player.name;
  img.src=avatarSrc(player);
  img.addEventListener('error',()=>{if(img.src!==STEVE_SVG)img.src=STEVE_SVG;});

  const meta=el('div','row-meta');
  meta.appendChild(el('strong','',player.name));
  meta.appendChild(el('small','',player.uuid||t('noUuid')));

  const badge=el('span','badge '+(player.isOnline?'ok':''),player.isOnline?t('onlineBadge'):t('offlineBadge'));

  btn.append(img,meta,badge);
  btn.addEventListener('click',()=>openPlayerModal(player,lists,isOperatorCard));
  li.appendChild(btn);
  return li;
}

function renderListCard(title,countLabel,items,emptyText,lists,isOperatorCard){
  const card=el('section','card');
  const head=el('div','section-head');
  head.appendChild(el('h3','',title));
  head.appendChild(el('span','badge',countLabel));
  card.appendChild(head);
  if(!items.length){
    card.appendChild(el('div','empty',emptyText));
    return card;
  }
  const ul=el('ul','list');
  for(const item of items)ul.appendChild(makePlayerRow(item,lists,isOperatorCard));
  card.appendChild(ul);
  return card;
}

function renderWhitelistCard(lists){
  const card=el('section','card');
  const canMod=Boolean(state&&state.canModerate);
  const running=Boolean(state&&state.running);
  const enabled=Boolean(state&&state.whitelistEnabled);

  const bar=el('div','wl-bar');
  const st=el('div','wl-state');
  st.appendChild(el('strong','',t('whitelistTitle')));
  st.appendChild(el('span','badge '+(enabled?'ok':''),enabled?t('whitelistEnabled'):t('whitelistDisabled')));
  bar.appendChild(st);

  if(canMod){
    const toggle=el('button',enabled?'btn-danger':'btn-primary',enabled?t('disableWhitelist'):t('enableWhitelist'));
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
  card.appendChild(bar);

  if(canMod){
    if(running){
      const form=el('form','wl-form');
      const input=document.createElement('input');
      input.type='text';
      input.maxLength=16;
      input.placeholder=t('addPlayerPlaceholder');
      input.disabled=hostBusy||actionBusy;
      const addBtn=el('button','btn-primary',t('addPlayer'));
      addBtn.type='submit';
      addBtn.disabled=hostBusy||actionBusy;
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
      form.append(input,addBtn);
      card.appendChild(form);
    }else{
      card.appendChild(el('div','banner',t('whitelistStoppedHint')));
    }
  }

  if(!lists.wl.length){
    card.appendChild(el('div','empty',t('noWhitelist')));
    return card;
  }

  const ul=el('ul','list');
  for(const item of lists.wl){
    const li=makePlayerRow(item,lists,false);
    if(canMod){
      const rem=el('button','btn-danger','✕');
      rem.type='button';
      rem.title=t('removeWhitelist');
      rem.setAttribute('aria-label',t('removeWhitelist')+': '+item.name);
      rem.disabled=hostBusy||actionBusy;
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
  card.appendChild(ul);
  return card;
}

function renderBannedCard(title,items,emptyText){
  const card=el('section','card');
  const head=el('div','section-head');
  head.appendChild(el('h3','',title));
  head.appendChild(el('span','badge danger',String(items.length)));
  card.appendChild(head);
  if(!items.length){
    card.appendChild(el('div','empty',emptyText));
    return card;
  }
  const canMod=Boolean(state&&state.canModerate);
  const running=Boolean(state&&state.running);
  const ul=el('ul','list');
  for(const b of items){
    const li=el('li','row');
    const meta=el('div','row-meta');
    meta.appendChild(el('strong','',b.label));
    meta.appendChild(el('small','',b.detail));
    li.appendChild(meta);
    if(canMod){
      const btn=el('button','btn-primary',t('pardon'));
      btn.type='button';
      btn.disabled=hostBusy||actionBusy||!running;
      if(!running)btn.title=t('runningRequired');
      btn.addEventListener('click',async()=>{
        await runMutation(async()=>{
          await rpc('players.pardon',{kind:b.kind,target:b.label});
          showNotice('ok',t('actionSuccess',{detail:'pardon '+b.label}));
        });
      });
      li.appendChild(btn);
    }
    ul.appendChild(li);
  }
  card.appendChild(ul);
  return card;
}

function openPlayerModal(player,lists,isOperatorCard){
  const inSet=(names,uuids)=>Boolean((player.name&&names.has(player.name.toLowerCase()))||(player.uuid&&uuids.has(player.uuid.toLowerCase())));
  selectedPlayer={
    name:player.name,
    uuid:player.uuid||'',
    isOnline:player.isOnline,
    isOperator:isOperatorCard||inSet(lists.opNames,lists.opUuids),
    isWhitelisted:inSet(lists.wlNames,lists.wlUuids)
  };
  confirmDelete=false;
  renderModal();
}

function closeModal(){
  selectedPlayer=null;
  confirmDelete=false;
  document.getElementById('modalBackdrop').hidden=true;
}

function renderModal(){
  const backdrop=document.getElementById('modalBackdrop');
  if(!selectedPlayer){backdrop.hidden=true;return;}
  backdrop.hidden=false;

  document.getElementById('modalTitle').textContent=t('modalTitle');
  document.getElementById('modalCloseBtn').textContent=t('close');
  document.getElementById('modalDesc').textContent=t('modalDesc',{name:selectedPlayer.name});

  const box=document.getElementById('modalActions');
  box.replaceChildren();
  const running=Boolean(state&&state.running);
  const disabled=hostBusy||actionBusy;

  const addCmdBtn=(cls,label,action,needOnline)=>{
    const btn=el('button',cls,label);
    btn.type='button';
    btn.disabled=disabled||!running||(needOnline&&!selectedPlayer.isOnline);
    if(!running)btn.title=t('runningRequired');
    else if(needOnline&&!selectedPlayer.isOnline)btn.title=t('offlineKickHint');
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

  addCmdBtn('',t('kick'),'kick',true);
  addCmdBtn('',selectedPlayer.isOperator?t('removeOp'):t('makeOp'),selectedPlayer.isOperator?'deop':'op',false);
  addCmdBtn('',selectedPlayer.isWhitelisted?t('removeWl'):t('addWl'),selectedPlayer.isWhitelisted?'whitelist-remove':'whitelist-add',false);
  addCmdBtn('btn-warn',t('ban'),'ban',false);
  addCmdBtn('btn-warn',t('banIp'),'ban-ip',false);

  const delBtn=el('button','btn-danger',t('deleteData'));
  delBtn.type='button';
  delBtn.disabled=disabled||!selectedPlayer.uuid;
  if(!selectedPlayer.uuid)delBtn.title=t('deleteDataNoUuid');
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
  document.getElementById('subtitle').textContent=t('subtitle');
  document.getElementById('searchInput').placeholder=t('search');
  document.getElementById('refreshBtn').textContent=t('refresh');
  document.getElementById('refreshBtn').disabled=hostBusy||actionBusy;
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
    const btn=el('button','filter-btn'+(filter===id?' active':''),label);
    btn.type='button';
    btn.addEventListener('click',()=>{filter=id;render();});
    filterBar.appendChild(btn);
  }

  const content=document.getElementById('contentArea');
  content.replaceChildren();
  if(!state){
    content.appendChild(el('div','card',t('loading')));
    return;
  }

  if(filter==='all'){
    const grid=el('div','grid');
    grid.appendChild(renderListCard(t('onlinePlayers'),state.onlinePlayers+' / '+state.maxPlayers,lists.online,t('noOnline'),lists,false));
    grid.appendChild(renderListCard(t('operators'),String(lists.ops.length),lists.ops,t('noOperators'),lists,true));
    content.appendChild(grid);
  }else if(filter==='admins'){
    content.appendChild(renderListCard(t('operators'),String(lists.ops.length),lists.ops,t('noOperators'),lists,true));
  }else if(filter==='whitelist'){
    content.appendChild(renderWhitelistCard(lists));
  }else if(filter==='banned'){
    const bannedPlayers=lists.banned.filter(b=>b.kind==='player');
    const bannedIPs=lists.banned.filter(b=>b.kind==='ip');
    const grid=el('div','grid');
    grid.appendChild(renderBannedCard(t('bannedPlayers'),bannedPlayers,t('noBannedPlayers')));
    grid.appendChild(renderBannedCard(t('bannedIPs'),bannedIPs,t('noBannedIPs')));
    content.appendChild(grid);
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
    setTimeout(()=>{void refreshState();},500);
    await refreshState();
  }catch(err){
    showNotice('err',(err&&err.message)||'Operation failed');
  }finally{
    actionBusy=false;
    render();
  }
}

document.getElementById('searchInput').addEventListener('input',e=>{search=e.target.value;render();});
document.getElementById('refreshBtn').addEventListener('click',()=>{notice={kind:'',text:''};void refreshState();});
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
