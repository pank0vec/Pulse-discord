function paletteUI(container,write){
 const themes=[
 ['Орбита','#11101B','#1E1C2C','#AA94FF','#F6F4FF','#BDB8D0','#383547',15],
 ['Лагуна','#071E20','#102E30','#45E1C3','#E7FCF9','#ABCFCA','#26494A',21],
 ['Закат','#27151B','#392129','#FF996E','#FFF7EE','#E1BCC3','#573740',12],
 ['Графит','#0B0D0E','#171A1D','#C0F16D','#F3F6F8','#B5BDC5','#34393D',5],
 ['Снег','#F1F4FB','#FFFFFF','#315AD6','#18213C','#505F76','#D6DEED',16]]
 const root=document.documentElement
 function rgb(hex){return [1,3,5].map(i=>parseInt(hex.slice(i,i+2),16))}
 function blend(a,b,f){return '#'+rgb(a).map((v,i)=>Math.round(v*(1-f)+rgb(b)[i]*f).toString(16).padStart(2,'0')).join('')}
 function lum(c){const v=rgb(c).map(n=>n/255).map(n=>n<=.04045?n/12.92:((n+.055)/1.055)**2.4);return v[0]*.2126+v[1]*.7152+v[2]*.0722}
 function ratio(a,b){const x=lum(a)+.05,y=lum(b)+.05;return Math.max(x/y,y/x)}
 function safe(c,bg,end){for(let i=0;i<20&&ratio(c,bg)<5;i++)c=blend(c,end,.11);return c}
 const valid=c=>/^#[0-9a-f]{6}$/i.test(c||'')
 const find=s=>container.querySelector(s)
 let current=0,custom=[],colors=[],stamp='',dirty=false,saving=false
 container.innerHTML='<div class="themeList"></div><div class="colorControls"><label class="pickerLabel">Свой цвет <input type="color" aria-label="Выбрать цвет"></label><input class="hex" aria-label="HEX-код" spellcheck="false" maxlength="7" placeholder="#AA94FF"><button class="apply">Применить</button><button class="reset">Сбросить цвет</button></div><div class="feedback" role="status"></div>'
 const color=find('[type=color]'),hex=find('.hex'),feedback=find('.feedback')
 const advanced=!!window.customTheme
 if(advanced){
  const box=document.createElement('div')
  box.className='themeCustom'
  box.innerHTML='<label>Фон <input type="color" class="cbg"></label><label>Панели <input type="color" class="cpanel"></label><label>Текст <input type="color" class="cfg"></label><label>Скругление <input type="range" class="cradius" min="0" max="32"><output></output></label><button class="defaults">Сбросить тему</button>'
  container.insertBefore(box,feedback)
  box.oninput=()=>{dirty=true;paint(color.value);feedback.textContent="Предпросмотр · нажми «Применить»"}
  find('.defaults').onclick=()=>commit(current,'',true)
 }
 function design(i){
  const d=custom[i],v=themes[i]
  return d?.Enabled&&[d.BG,d.Panel,d.Text].every(valid)?d:{BG:v[1],Panel:v[2],Text:v[4],Radius:v[7],Enabled:false}
 }
 function draft(){
  return advanced?{BG:find('.cbg').value,Panel:find('.cpanel').value,Text:find('.cfg').value,Radius:+find('.cradius').value,Enabled:true}:design(current)
 }
 const buttons=themes.map(([name,bg,panel,accent,fg,sub,line,radius],i)=>{
 const btn=document.createElement('button')
 btn.className='preset'
 btn.style.cssText='--pbg:'+bg+';--ppanel:'+panel+';--pfg:'+fg+';--pr:'+radius/2+'px;--pline:'+line
 btn.innerHTML='<span class="sample"><span class="mini"><i></i><b></b><em></em></span><span class="minirow"></span><span class="minirow"></span></span><span class="themeName">'+name+'</span>'
 btn.onclick=()=>commit(i,colors[i]||'',false,true)
 find('.themeList').append(btn);return btn
 })
 function paint(c){
 const d=draft(),bg=d.BG,panel=d.Panel,radius=d.Radius,light=lum(panel)>.18,end=light?'#000000':'#ffffff'
 const fg=safe(d.Text,panel,end),sub=safe(blend(panel,fg,.68),panel,end),line=blend(panel,fg,.20)
 if(advanced)find('output').textContent=radius+' px'
 const hero=blend(panel,c,light?.08:.105)
 const values={bg,panel,fg,sub,line,hero,radius:radius+'px',accent:c,ink:lum(c)>.179?'#000000':'#ffffff',mark:safe(c,hero,end),soft:blend(panel,c,.125),control:blend(panel,fg,light?.08:.105),success:light?'#067049':'#80E7BC',warn:light?'#984B04':'#FFD196',border:safe(c,panel,end)}
 root.style.colorScheme=light?'light':'dark'
 root.dataset.theme=current
 for(const [k,v] of Object.entries(values))root.style.setProperty('--'+k,v)
 buttons.forEach((b,i)=>{b.setAttribute('aria-pressed',String(i===current));b.style.setProperty('--pc',i===current?c:colors[i]||themes[i][3])})
 }
 function draw(){
 if(advanced){
 const d=design(current)
 find('.cbg').value=d.BG;find('.cpanel').value=d.Panel;find('.cfg').value=d.Text;find('.cradius').value=d.Radius
 }
 const c=colors[current]||themes[current][3]
 color.value=c;hex.value=c.toUpperCase();paint(c);dirty=false
 }
 async function commit(i,c,reset=false,preset=false){
 if(saving)return
 if(c&&!valid(c)){feedback.textContent='Введи шесть цифр HEX, например #56B4FF';return}
 saving=true
 try{
 const d=reset?{...design(i),Enabled:false}:draft()
 if(advanced&&!reset&&!preset&&[d.Panel,d.BG].some(x=>ratio(x,d.Text)<4.5)){
  feedback.textContent='Увеличь контраст текста с фоном и панелями';return
 }
 const e=advanced&&!preset?await window.customTheme(i,c||themes[i][3],d):await write(i,c)
 if(!e&&advanced&&!preset)custom[i]=d
 if(e){feedback.textContent=e;return}
 colors[i]=c.toUpperCase();current=i;draw()
 feedback.textContent='Сохранено · '+themes[i][0]
 }catch{feedback.textContent='Для сохранения запусти Pulse на ПК.'}
 finally{saving=false}
 }
 color.oninput=()=>{dirty=true;hex.value=color.value.toUpperCase();paint(color.value);feedback.textContent='Предпросмотр'}
 hex.oninput=()=>{dirty=true;const c='#'+hex.value.replace(/^#/,'');feedback.textContent=valid(c)?'Предпросмотр':'Формат цвета — #RRGGBB';if(valid(c)){color.value=c;paint(c)}}
 find('.apply').onclick=()=>commit(current,'#'+hex.value.replace(/^#/,''))
 hex.onkeydown=e=>{if(e.key==='Enter')find('.apply').click();if(e.key==='Escape'){draw();feedback.textContent=''}}
 find('.reset').onclick=()=>commit(current,'')
 draw()
 return a=>{
 if(!a||dirty||saving||stamp===JSON.stringify(a))return
 stamp=JSON.stringify(a)
 current=Number.isInteger(a.Theme)&&themes[a.Theme]?a.Theme:0
 custom=(a.Custom||[]).slice()
 colors=themes.map((_,i)=>valid(a.Colors?.[i])?a.Colors[i]:'')
 draw()
 }
}

