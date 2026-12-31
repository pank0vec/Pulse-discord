let last=0
window.addEventListener('pulse-metadata-v1',e=>{
 if(typeof e.detail!=='string'||e.detail.length>4096)return

 try{
 const d=JSON.parse(e.detail)
 if(Date.now()-last<200&&d.playing)return
 last=Date.now()
 d.path=location.pathname
 d.videoId=new URL(location.href).searchParams.get('v')||''
 chrome.runtime.sendMessage(d).catch(()=>{})
 }catch{}
})
