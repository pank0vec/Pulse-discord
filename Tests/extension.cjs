const assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs'),path=require('node:path');
const src=name=>fs.readFileSync(path.join(__dirname,'..','Extension',name),'utf8');
function event(){let listener;return{addListener(f){listener=f},fire(...args){return listener?.(...args)}}}
async function worker(){
 const onMessage=event(),onRemoved=event(),calls=[];
 let receive=true,activeOnly=true,backgroundReaction=true;
 const chrome={runtime:{getURL:p=>'chrome-extension://pulse/'+p,onMessage,onInstalled:event(),onStartup:event()},storage:{local:{async get(){return{pair:'a'.repeat(32)}}}},alarms:{async get(){return{}},async create(){},onAlarm:event()},tabs:{onRemoved}};
 vm.runInNewContext(src('worker.js'),{chrome,URL,AbortSignal,fetch:async(url,opt)=>{const body=JSON.parse(opt.body);calls.push({body,opt,url});return{ok:true,json:async()=>({receive,activeOnly,backgroundReaction})}}});
 const tab={id:1,active:true,audible:true,incognito:false,mutedInfo:{muted:false}};
 const sender={tab,frameId:0,url:'https://www.youtube.com/watch?v=abcdefghijk'};
 const msg={playing:true,title:'Test track',artist:'Test artist',kind:'video',position:35,duration:190,videoId:'abcdefghijk'};
 const send=(data,s=sender)=>new Promise(resolve=>{if(onMessage.fire(data,s,resolve)!==true)resolve(undefined)});
 await send({...msg,category:'music'});
 const packet=calls.find(x=>x.body.title==='Test track');
 assert.equal(packet.body.category,'music');assert.equal(packet.body.position,35);assert.equal(packet.body.playing,true);assert.equal(packet.opt.headers['X-Pulse-Key'],'a'.repeat(32));assert.equal(packet.opt.redirect,'error');assert.equal(packet.opt.credentials,'omit');
 await send({...msg,category:'pending'});assert.equal(calls.at(-1).body.category,'pending');
 await send({...msg,category:'shorts',path:'/shorts/abcdefghijk'},{...sender,url:'https://www.youtube.com/shorts/abcdefghijk'});assert.equal(calls.at(-1).body.category,'shorts');assert.equal(calls.at(-1).body.mediaID,'abcdefghijk');
 await send({...msg,category:'music',videoId:'zyxwvutsrqp'});assert.equal(calls.at(-1).body.category,undefined);
 let count=calls.length;
 await send(msg,{...sender,frameId:1});
 await send(msg,{...sender,tab:{...tab,incognito:true}});
 assert.equal(calls.length,count);
 receive=false;await send({...msg,category:'music'});assert.equal(calls.at(-1).body.action,'ping');
 receive=true;await send(msg,{...sender,tab:{...tab,active:false}});
 assert.equal(calls.at(-1).body.playing,false);assert.equal(calls.at(-1).body.title,undefined);
 assert.equal(calls.at(-1).body.backgroundPlaying,true);
 assert.equal(calls.at(-1).body.artist,undefined);
 backgroundReaction=false;await send(msg,{...sender,tab:{...tab,active:false}});
 assert.equal(calls.at(-1).body.backgroundPlaying,false);
 activeOnly=false;await send({...msg,hasMedia:true,visible:false},{...sender,tab:{...tab,active:false,audible:false}});
 assert.equal(calls.at(-1).body.playing,true);assert.equal(calls.at(-1).body.active,false);
 assert.equal(calls.at(-1).body.title,msg.title);
 await send({...msg,hasMedia:true,visible:false},{...sender,tab:{...tab,active:true,audible:false,mutedInfo:{muted:true}}});
 assert.equal(calls.at(-1).body.playing,false);assert.equal(calls.at(-1).body.title,'');
 await send({...msg,hasMedia:true,visible:false},{...sender,tab:{...tab,audible:false}});
 assert.equal(calls.at(-1).body.active,false);assert.equal(calls.at(-1).body.playing,true);
 await send({playing:false,ended:true,position:190});
 assert.equal(calls.at(-1).body.ended,true);
 console.log('PASS: authenticated local transport, frames/incognito, receive and focus, ended');
}
function player(){
 class CE extends Event{constructor(type,opts){super(type);this.detail=opts.detail}}
 const window=new EventTarget(),document=new EventTarget(),events=[],timers=new Map();
 let i=0, now=1000;
 const media={paused:false,ended:false,muted:false,volume:1,tagName:'AUDIO',currentTime:42,duration:180,title:'Test track'};
 document.querySelectorAll=()=>[media];document.querySelector=s=>s==='audio,video'?media:null;
 window.addEventListener('pulse-metadata-v1',e=>events.push(JSON.parse(e.detail)));
 const context=vm.createContext({window,document,navigator:{mediaSession:{metadata:{title:'Test track',artist:'Test artist',artwork:[]}}},location:{hostname:'example.com',pathname:'/song'},Event,CustomEvent:CE,AbortController,Date:{now:()=>now},setInterval:fn=>{timers.set(++i,fn);return i},clearInterval:id=>timers.delete(id)});
 vm.runInContext(src('player.js'),context);assert.equal(events.at(-1).playing,true);assert.equal(events.at(-1).position,42);
 assert.equal(events.at(-1).hasMedia,true);
 // No interval callback: hidden playback still reports media timeupdate.
 now+=1100;media.currentTime=43;document.dispatchEvent(new Event('timeupdate'));
 assert.equal(events.at(-1).playing,true);assert.equal(events.at(-1).position,43);
 media.paused=true;document.dispatchEvent(new Event('pause'));assert.equal(events.at(-1).playing,false);
 media.ended=true;document.dispatchEvent(new Event('ended'));assert.equal(events.at(-1).ended,true);
 media.ended=false;media.paused=false;document.dispatchEvent(new Event('playing'));assert.equal(events.at(-1).playing,true);
 media.currentTime=85;document.dispatchEvent(new Event('seeked'));assert.equal(events.at(-1).position,85);
 vm.runInContext(src('player.js'),context);assert.equal(timers.size,1);
 window.dispatchEvent(new Event('pulse-stop-v2'));assert.equal(timers.size,0);assert.equal(media.paused,false);
 console.log('PASS: passive media metadata, pause, end, resume, seek, reattach and detach');
}

async function categories(){
 let now=1000,genre='Music',id='abcdefghijk'
 const window=new EventTarget(),messages=[]
 const location=new URL('https://www.youtube.com/watch?v=abcdefghijk')
 const document={querySelector:s=>({content:s.includes('videoId')?id:genre})}
 vm.runInNewContext(src('relay.js'),{window,location,URL,document,Date:{now:()=>now},chrome:{runtime:{sendMessage:async m=>messages.push(m)}}})
 async function read(){
  now+=1200
  window.dispatchEvent(Object.assign(new Event('pulse-metadata-v1'),{detail:JSON.stringify({playing:true,category:'music'})}))
  await new Promise(setImmediate);return messages.at(-1).category
 }
 assert.equal(await read(),'music')
 location.search='?v=zyxwvutsrqp'
 assert.equal(await read(),'pending')
 id='zyxwvutsrqp';genre='Игры'
 assert.equal(await read(),'video')
 genre='Entertainment';assert.equal(await read(),undefined)
 genre='Comedy';assert.equal(await read(),'nonmusic')
 location.pathname='/shorts/abcdefghijk';location.search='';assert.equal(await read(),'shorts')
 location.pathname='/watch';location.search='?v=zyxwvutsrqp'
 location.hostname='example.org';genre='Music';assert.equal(await read(),undefined)
 console.log('PASS: category follows current YouTube ID, rejects stale and untrusted hints')
}
worker().then(player).then(categories).catch(e=>{console.error(e);process.exit(1)})
