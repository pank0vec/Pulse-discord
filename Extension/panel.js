const el=s=>document.querySelector(s)
let id='',busy=false,timerID=''
const syncTheme=paletteUI(el('#palette'),async(themeIndex,themeColor)=>{
 const r=await chrome.runtime.sendMessage({action:'theme',themeIndex,themeColor})
 return r?r.error||'':'Для сохранения запусти Pulse на ПК.'
})
const cover=el('#cover')
cover.onload=()=>cover.hidden=false
cover.onerror=()=>cover.hidden=true
async function refresh(action='status',minutes=0){
 if(busy&&action==='status')return
 busy=true
 try{
 const r=await chrome.runtime.sendMessage({action,minutes,decisionID:action==='ignore'?timerID:id,title:el('#title').value,artist:el('#artist').value})
 syncTheme(r?.appearance)
 const t=r?.track||{},q=r?.question||{},meta=r?.rich||{}
 timerID=q.ID?'q'+q.ID:r?.displayID||''
 el('#times').hidden=!timerID
 el('#which').textContent=q.ID?'Игнорировать запись из вопроса':'Игнорировать этот трек'
 el('h2').textContent=r?(r.paused?'Показ выключен':(r.idle?'Ⅱ Пауза · ':'')+(t.title||'Жду музыку')):'Проверь Pulse и код подключения'
 el('p').textContent=[t.artist,meta.service||t.source].filter(Boolean).join(' • ')
 el('small').textContent=r?(t.title?r.status:r.reason||r.status):'Нет связи с приложением'
 el('#pause').disabled=!r||r.configured===false||r.paused
 el('#allowTab').disabled=!r||!r.receive
 el('#pause').textContent=r?.paused?'Включи показ в Pulse':'Скрыть в Discord'
 if(cover.dataset.url!==meta.cover){
 cover.hidden=true;cover.dataset.url=meta.cover||''
 if(meta.cover)cover.src=meta.cover
 else cover.removeAttribute('src')
 }
 const bar=el('progress');bar.hidden=!(t.duration>0&&t.duration<86400)
 if(!bar.hidden){bar.max=t.duration;bar.value=meta.position}
 el('section').hidden=!q.ID
 if(id!==q.ID){
 id=q.ID
 const song=q.Mode==='song'
 el('#questionTitle').textContent=song?'Это песня?':'Это музыка?'
 el('#yes').textContent=song?'Да, пропустить':'Да, показать трек'
 el('#skip').textContent=song?'Нет, скрыть':'Нет, пропустить'
 el('#questionHint').textContent=song?'Да — показать песню в Pulse и Discord.':''
 el('#source').textContent=[q.Source,q.Reason].filter(Boolean).join(' · ')
 el('#title').value=q.Title||''
 el('#artist').value=q.Artist||''
 }
 if(action!=='status')el('#error').textContent=r?.error||''
 }finally{busy=false}
}
el('#pause').onclick=()=>refresh('toggle')
el('#yes').onclick=()=>refresh('yes')
el('#skip').onclick=()=>refresh('no')
refresh()
setInterval(()=>refresh(),1200)

for(const btn of document.querySelectorAll('[data-min]'))btn.onclick=()=>{
 const n=Number(btn.dataset.min)||Number(el('#minutes').value)
 if(!Number.isInteger(n)||n!==-1&&n<1||n>525600){el('#error').textContent='Укажи целое число минут от 1 до 525600';return}
 refresh('ignore',n)
}

const note=text=>el('#note').textContent=text
el('#pairSave').onclick=async()=>{
 const pair=el('#pairCode').value.trim().toLowerCase()
 if(!/^[0-9a-f]{32}$/.test(pair))return note('Нужны 32 символа кода из Pulse.')
 await chrome.storage.local.set({pair})
 el('#pairCode').value=''
 const ok=await chrome.runtime.sendMessage({action:'ping'})
 if(!ok){await chrome.storage.local.remove('pair');note('Проверь код и запусти Pulse.')}
 else {el('#setup').open=false;note(ok.receive?'Подключено. Разреши нужную вкладку.':'Выбери «Расширение браузера» в Pulse.')}
 refresh()
}
el('#unpair').onclick=async()=>{await chrome.storage.local.remove('pair');note('Код удалён. Для полного отзыва нажми «Отозвать доступ» в Pulse.');refresh()}
async function inject(stop){
 try{
 const [tab]=await chrome.tabs.query({currentWindow:true,active:true})
 if(tab?.incognito||!tab?.url?.startsWith('https://'))return note('Выбери обычную вкладку HTTPS.')
 const target={tabId:tab.id}
 if(stop){
 await chrome.scripting.executeScript({target,func:()=>globalThis.pulseStop?.()})
 note('Остановлено. Для удаления карточки нажми «Скрыть в Discord».')
 }else{
 await chrome.scripting.executeScript({target,files:['relay.js']})
 await chrome.scripting.executeScript({target,files:['player.js'],world:'MAIN'})
 note('Вкладка подключена до обновления страницы.')
 }
 }catch{note('Нет доступа. Открой панель на вкладке плеера.')}
}
el('#allowTab').onclick=()=>inject(false)
el('#stopTab').onclick=()=>inject(true)
if(chrome.storage)chrome.storage.local.get('pair').then(({pair})=>el('#setup').open=!pair)
