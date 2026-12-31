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
 el('h2').textContent=r?(r.paused?'Показ выключен':(r.idle?'Ⅱ Пауза · ':'')+(t.title||'Жду музыку')):'Запусти Pulse.exe'
 el('p').textContent=[t.artist,meta.service||t.source].filter(Boolean).join(' • ')
 el('small').textContent=r?(t.title?r.status:r.reason||r.status):'Нет связи с приложением'
 el('#pause').disabled=!r
 el('#pause').textContent=r?.paused?'Включить показ':'Скрыть в Discord'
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
 if(!Number.isInteger(n)||n<1||n>525600){el('#error').textContent='Укажи целое число минут от 1 до 525600';return}
 refresh('ignore',n)
}
