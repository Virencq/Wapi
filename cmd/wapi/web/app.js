'use strict';
const $=id=>document.getElementById(id);
let me,people={},active='',cursor=0,historyList=[],signup=true,timer,busy=false;
function note(msg){$('toast').textContent=msg;$('toast').hidden=false;clearTimeout(timer);timer=setTimeout(()=>$('toast').hidden=true,3500)}
async function api(path,body){
 const res=await fetch('/app/'+path,{headers:{'X-Wapi':'1'},method:body===undefined?'GET':'POST',body});
 if(!res.ok){if(res.status===401&&me)location.reload();throw Error((await res.json()).error.message)}
 return path.startsWith('file?')?res.blob():res.json();
}
window.onunhandledrejection=e=>note(e.reason.message);
$('toggle').onclick=()=>{
 signup=!signup;$('choice').hidden=!signup;$('heading').textContent=signup?'Create a test account':'Welcome back';
 $('submitBtn').textContent=signup?'Create account':'Sign in';$('toggle').textContent=signup?'Sign in instead':'Create a test account';
};
$('login').onsubmit=async e=>{
 e.preventDefault();
 await api(signup?'signup':'login',JSON.stringify({Name:$('namebox').value,Password:$('password').value,Business:$('biz').checked}));
 location.reload();
};
$('exit').onclick=async()=>{cancelRecording();hang();await api('logout','');location.reload()};
function el(tag,text,cls){const e=document.createElement(tag);e.textContent=text;if(cls)e.className=cls;return e}
let threads={},reads={},unavailable={},replies=[],version=0,tab='all',sending=false,view='chats',callHistory=[];
const latest={},counts={},dated={},drafts={},pendingRead={};
let replyTarget=0;const audioURLs=new Set();
const mobile=matchMedia('(max-width:760px)');
const isOpen=()=>active&&(!mobile.matches||$('app').classList.contains('open'));
const clock=t=>new Date(t).toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'});
const day=t=>new Date(t).toLocaleDateString([],{month:'short',day:'numeric',year:'numeric'});
const label=s=>({follow:'Follow-up',done:'Done'})[s]||'';
function contacts(){
 if(view!=='chats')return;
 const fragment=document.createDocumentFragment();
 const term=$('filter').value.trim().toLowerCase();
 const matches=new Set();
 if(term)for(const m of historyList)if(m.Text.toLowerCase().includes(term))matches.add(m.From===me.ID?m.To:m.From);
 const users=Object.values(people).filter(u=>u.ID!==me.ID).sort((a,b)=>Number(!!threads[b.ID]?.Pinned)-Number(!!threads[a.ID]?.Pinned)||(latest[b.ID]?.ID||0)-(latest[a.ID]?.ID||0));
 let shown=0;
 for(const u of users){
 const id=u.ID,unread=counts[id]||0,t=threads[id]||{};
 if(term&&!u.Name.toLowerCase().includes(term)&&!matches.has(id)&&!id.includes(term))continue;
 if(tab==='unread'&&!unread||['follow','done'].includes(tab)&&t.Status!==tab||tab==='due'&&(!t.FollowUp||Date.parse(t.FollowUp)>Date.now()||t.Status==='done'))continue;
 const btn=el('button','',active===id?'active':''),title=el('span',u.Name,'grow');
 const last=latest[id],tail=el('div','');
 title.append(el('small',t.Blocked?'Blocked':last?((last.From===me.ID?'You · ':'')+(last.Text||last.File.toUpperCase())):(u.Business?'Business':'Personal')+' · '+id));
 if(last)tail.append(el('time',day(last.Time)===day(Date.now())?clock(last.Time):day(last.Time)));
 if(unread)tail.append(el('b',unread,'count'));else if(t.FollowUp&&Date.parse(t.FollowUp)<=Date.now()&&t.Status!=='done')tail.append(el('b','Due','label'));else if(t.Pinned||label(t.Status))tail.append(el('b',(t.Pinned?'Pinned · ':'')+label(t.Status),'label'));
 btn.append(el('b',Array.from(u.Name)[0].toUpperCase(),'avatar tone'+id%4),title,tail);
 btn.onclick=()=>openChat(id);fragment.append(btn);shown++;
 }
 $('list').replaceChildren(fragment);$('hint').hidden=shown>0;
 $('hint').textContent=users.length?'No matching conversations.':'Open this address in a private window and create a second account.';
}
function sendChange(to,data){return api('thread?to='+to,JSON.stringify(data))}
async function markRead(){
 if(!isOpen()||document.hidden||unavailable[active]||!counts[active])return;
 const id=active,last=historyList.findLast(m=>m.From===id)?.ID;
 if(!last||pendingRead[id]>=last)return;
 pendingRead[id]=last;
 try{await sendChange(id,{Read:last})}catch(e){pendingRead[id]=0;throw e}
}
function controls(){
 if(!active)return;
 const locked=!!unavailable[active],t=threads[active]||{};
 $('bar').hidden=locked||!!recording;$('unavailable').hidden=!locked;
 $('video').disabled=$('audio').disabled=locked;
 $('block').textContent=t.Blocked?'Unblock contact':'Block contact';
 $('stage').value=t.Status||'open';
 $('number').textContent=[people[active].Business?'Business':'Personal',active,label(t.Status)].filter(Boolean).join(' · ');
}
function openChat(id){
 cancelRecording();
 if(active)drafts[active]=$('textbox').value;
 for(const u of audioURLs)URL.revokeObjectURL(u);audioURLs.clear();active=id;clearReply();$('textbox').value=drafts[id]||'';$('app').classList.add('open');$('empty').hidden=true;
 $('top').hidden=$('stream').hidden=false;
 $('peer').textContent=$('threadTitle').textContent=people[id].Name;
 $('profileOpen').hidden=!me.Business;
 if(!$('profilePanel').hidden)showProfile();
 $('badge').textContent=Array.from(people[id].Name)[0].toUpperCase();$('badge').className='avatar tone'+id%4;
 controls();$('stream').replaceChildren();dated.last=null;
 historyList.forEach(render);scrollEnd();contacts();markRead();
}
function scrollEnd(){const s=$('stream');s.scrollTop=s.scrollHeight}
function render(m){
 if(!active||(m.From!==active&&m.To!==active))return;
 if(day(m.Time)!==dated.last){dated.last=day(m.Time);$('stream').append(el('div',dated.last===day(Date.now())?'Today':dated.last,'day'))}
 const mine=m.From===me.ID,b=el('div','','bubble'+(mine?' mine':''));
 if(m.ReplyTo){
  const original=historyList.find(x=>x.ID===m.ReplyTo);
  if(original){const q=el('blockquote',(original.From===me.ID?'You':people[original.From]?.Name||'Contact')+' · '+(original.Text||original.File.toUpperCase()),'quoted');b.append(q)}
 }
 b.append(document.createTextNode(m.Text));
 const respond=el('button','↩','reply-action');respond.title='Reply';respond.setAttribute('aria-label','Reply to message');
 respond.onclick=()=>{replyTarget=m.ID;$('replyText').textContent=(mine?'You':people[m.From]?.Name||'Contact')+' · '+(m.Text||m.File.toUpperCase());$('replyPreview').hidden=false;$('textbox').focus()};
 b.append(respond);
 if(m.File==='webm'||m.File==='ogg'){
 const wrap=el('div','','voice-message');
 const audio=el('audio','');audio.controls=true;audio.preload='none';audio.setAttribute('aria-label','Voice note');
 let objectURL;
 audio.addEventListener('play',async()=>{if(objectURL)return;try{
  const data=await api('file?id='+m.ID);
  objectURL=URL.createObjectURL(new Blob([data],{type:m.File==='webm'?'audio/webm':'audio/ogg'}));audioURLs.add(objectURL);audio.src=objectURL;await audio.play()
 }catch(e){note(e.message)}},{once:true});
 const load=el('button','▶ Play voice note','voice-play');
 load.onclick=async()=>{try{
  load.disabled=true;const data=await api('file?id='+m.ID);
  objectURL=URL.createObjectURL(new Blob([data],{type:m.File==='webm'?'audio/webm':'audio/ogg'}));audioURLs.add(objectURL);audio.src=objectURL;
  load.replaceWith(audio);await audio.play()
 }catch(e){load.disabled=false;note(e.message)}};
 wrap.append(load);b.append(wrap);
 } else if(m.File){
 const filename=m.Filename||('wapi.'+(m.File==='vidwebm'?'webm':m.File));
 const button=el('button','Download '+filename,'attachment-download');
 button.onclick=async()=>{const a=el('a','');a.download=filename;a.href=URL.createObjectURL(await api('file?id='+m.ID));a.click();setTimeout(()=>URL.revokeObjectURL(a.href),5000)};
 if(['png','jpg'].includes(m.File)){
  const image=el('img','','image-preview');image.alt='Image attachment: '+filename;image.loading='lazy';
  b.append(image);
  api('file?id='+m.ID).then(data=>{const u=URL.createObjectURL(new Blob([data],{type:m.File==='png'?'image/png':'image/jpeg'}));if(!b.isConnected){URL.revokeObjectURL(u);return}audioURLs.add(u);image.src=u}).catch(()=>{image.remove();note('Image preview unavailable')});
 }else if(['mp4','vidwebm'].includes(m.File)){
  const preview=el('button','▶ Preview video','video-preview-button');
  preview.onclick=async()=>{preview.disabled=true;try{const data=await api('file?id='+m.ID);const u=URL.createObjectURL(new Blob([data],{type:m.File==='mp4'?'video/mp4':'video/webm'}));if(!b.isConnected){URL.revokeObjectURL(u);return}audioURLs.add(u);const video=el('video','','video-preview');video.controls=true;video.playsInline=true;video.src=u;preview.replaceWith(video)}catch(e){preview.disabled=false;note(e.message)}};
  b.append(preview);
 }
 b.append(button);
 }
 const stamp=el('small',clock(m.Time));
 if(mine){const status=el('span',m.ID<=reads[active]?' · ✓✓ Read':' · ✓ Sent');status.dataset.mid=m.ID;stamp.append(status)}
 b.append(stamp);$('stream').append(b);
}
$('back').onclick=()=>{cancelRecording();$('app').classList.remove('open')};$('filter').oninput=()=>{if(view==='contacts')directory();else if(view==='calls')callRows($('callList'),callHistory.filter(c=>(people[c.from===me.ID?c.to:c.from]?.Name||'').toLowerCase().includes($('filter').value.toLowerCase())));else contacts()};
$('tabs').onclick=e=>{if(!e.target.dataset.tab)return;tab=e.target.dataset.tab;for(const b of $('tabs').children)b.classList.toggle('selected',b===e.target);contacts()};
document.addEventListener('visibilitychange',markRead);
mobile.addEventListener('change',markRead);
async function poll(){
 let delay=0;
 try{
 const s=await api('state?since='+cursor+'&version='+version);
 $('link').textContent='Local pilot';
 if(s.idle){if(view==='calls')await showCalls();return;}
 if(me&&me.ID!==s.me.ID){location.reload();return}
 if(!me){me=s.me;$('login').hidden=true;$('app').hidden=false;$('who').textContent=me.Name;$('role').textContent=(me.Business?'Business':'Personal')+' · '+me.ID;
 for(const k of ['settings','quick','workflow','businessNotes'])$(k).hidden=!me.Business;
 for(const b of $('tabs').querySelectorAll('[data-tab="follow"],[data-tab="due"],[data-tab="done"]'))b.hidden=!me.Business;
 }
 const previous=threads,oldReads=reads;
 threads=s.threads;reads=s.reads;unavailable=s.unavailable;replies=s.replies||[];
 people=s.people;cursor=s.cursor;version=s.version;
 const pane=$('stream'),nearEnd=pane.scrollHeight-pane.scrollTop-pane.clientHeight<70;
 for(const m of s.messages){
 const id=m.From===me.ID?m.To:m.From;latest[id]=m;
 if(m.To===me.ID&&m.ID>threads[id].Read)counts[id]=(counts[id]||0)+1;
 historyList.push(m);render(m)
 }
 for(const id of Object.keys(threads))if(previous[id]&&previous[id].Read!==threads[id].Read)counts[id]=historyList.filter(m=>m.From===id&&m.ID>threads[id].Read).length;
 if(active&&oldReads[active]!==reads[active])for(const e of pane.querySelectorAll('[data-mid]'))e.textContent=Number(e.dataset.mid)<=reads[active]?' · ✓✓ Read':' · ✓ Sent';
 if(nearEnd||s.messages.some(m=>m.From===me.ID&&m.To===active))scrollEnd();
 controls();if(view==='chats')contacts();if(view==='calls')showCalls();if(!$('profilePanel').hidden)refreshProfileFiles();markRead();
 if(active&&unavailable[active])cancelRecording();
 if(call&&unavailable[call.to])hang(false);
 for(const sig of s.signals||[])if(!unavailable[sig.from])await incoming(sig.from,sig.data);
 }catch(e){
 if(!me){$('login').hidden=false;return}
 $('link').textContent='Reconnecting';delay=1800;
 }finally{if(me)setTimeout(poll,delay)}
}
async function send(file,voice=false,expectedTo=active){
 const text=$('textbox').value;if(sending||(!file&&!text.trim()))return;
 const to=expectedTo,reply=active===to?replyTarget:0;sending=true;$('send').disabled=true;
 try{await api('send?to='+to+(file?'&file':'')+(file?.name?'&name='+encodeURIComponent(file.name):'')+(voice?'&voice=1':'')+(reply?'&reply='+reply:''),file||text);
 if(active===to&&replyTarget===reply)clearReply();
 if(!file&&active===to&&text===$('textbox').value)$('textbox').value='';
 }finally{sending=false;$('send').disabled=false}
}
let recording=null, recordingRequest=0;
function cancelRecording(){recordingRequest++;if(recording)stopRecording(false)}
function stopRecording(sendIt){
 const r=recording;if(!r)return;
 r.send=sendIt;r.recorder.stop();recording=null;
 clearInterval(r.timer);cancelAnimationFrame(r.frame);
 $('recordBar').hidden=true;$('bar').hidden=!!unavailable[active];
}
async function startRecording(){
 if(recording||sending||!active)return;
 if(!navigator.mediaDevices?.getUserMedia||typeof MediaRecorder==='undefined'){note('Voice recording is not supported in this browser');return}
 const to=active,request=++recordingRequest;let stream,context;
 try{
  stream=await navigator.mediaDevices.getUserMedia({audio:true});
  if(request!==recordingRequest||to!==active||unavailable[to]||view!=='chats'||!isOpen()){stream.getTracks().forEach(t=>t.stop());return}
  const options=MediaRecorder.isTypeSupported('audio/webm;codecs=opus')?{mimeType:'audio/webm;codecs=opus'}:MediaRecorder.isTypeSupported('audio/ogg;codecs=opus')?{mimeType:'audio/ogg;codecs=opus'}:null;
  if(!options)throw Error('This browser cannot record a supported voice format');
  const recorder=new MediaRecorder(stream,options),chunks=[];
  context=new AudioContext();const analyser=context.createAnalyser();analyser.fftSize=256;context.createMediaStreamSource(stream).connect(analyser);
  const r={to,stream,recorder,chunks,send:false,context};recording=r;
  recorder.ondataavailable=e=>{if(e.data.size)chunks.push(e.data)};
  recorder.onerror=()=>{if(recording===r)stopRecording(false);note('Recording failed')};
  recorder.onstop=async()=>{
   stream.getTracks().forEach(t=>t.stop());await context.close();
   if(r.send){const blob=new Blob(chunks,{type:recorder.mimeType});if(!blob.size)note('No audio recorded');else if(blob.size>2*1024*1024)note('Voice note exceeds 2 MiB');else await send(blob,true,to)}
  };
  recorder.start();$('bar').hidden=true;$('recordBar').hidden=false;
  const began=Date.now();
  r.timer=setInterval(()=>{const sec=Math.floor((Date.now()-began)/1000);$('recordTime').textContent='00:'+String(sec).padStart(2,'0');if(sec>=60)stopRecording(true)},250);
  const canvas=$('wave'),pen=canvas.getContext('2d'),samples=new Uint8Array(analyser.frequencyBinCount);
  function draw(){if(recording!==r)return;analyser.getByteTimeDomainData(samples);pen.clearRect(0,0,canvas.width,canvas.height);pen.strokeStyle='#0a8d78';pen.beginPath();samples.forEach((v,i)=>{const x=i*canvas.width/(samples.length-1),y=v*canvas.height/255;i?pen.lineTo(x,y):pen.moveTo(x,y)});pen.stroke();r.frame=requestAnimationFrame(draw)}draw();
 }catch(e){stream?.getTracks().forEach(t=>t.stop());if(context)context.close();note(e.message)}
}
$('recordVoice').onclick=startRecording;
$('discardVoice').onclick=()=>stopRecording(false);
$('sendVoice').onclick=()=>stopRecording(true);
addEventListener('beforeunload',()=>{cancelRecording();for(const u of audioURLs)URL.revokeObjectURL(u)});
function clearReply(){replyTarget=0;$('replyPreview').hidden=true;$('replyText').textContent=''}
$('cancelReply').onclick=clearReply;
function changeView(next){
 cancelRecording();view=next;$('app').classList.remove('open');$('filter').value='';
 $('list').hidden=next!=='chats';$('tabs').hidden=next!=='chats';$('hint').hidden=true;
 $('directory').hidden=next!=='contacts';$('callList').hidden=next!=='calls';
 document.querySelector('aside .pad h1').textContent=({chats:'Chats',calls:'Calls',contacts:'Contacts'})[next];
 for(const name of ['Chats','Calls','Contacts'])$('nav'+name).classList.toggle('selected',name.toLowerCase()===next);
 if(next==='chats')contacts();else if(next==='contacts')directory();else showCalls();
}
function directory(){
 const q=$('filter').value.toLowerCase();$('directory').replaceChildren();
 for(const u of Object.values(people).filter(u=>u.ID!==me.ID&&u.Name.toLowerCase().includes(q)).sort((a,b)=>a.Name.localeCompare(b.Name))){
 const b=el('button','', 'directory-item');b.append(el('b',Array.from(u.Name)[0].toUpperCase(),'avatar tone'+u.ID%4));
 const details=el('span',u.Name,'grow');details.append(el('small',(u.Business?'Business':'Personal')+' · '+u.ID));b.append(details);
 b.onclick=()=>{changeView('chats');openChat(u.ID)};$('directory').append(b);
 }
 if(!$('directory').children.length)$('directory').append(el('p','No contacts found.','pad'));
}
async function getCalls(){callHistory=await api('calls');return callHistory}
function callRows(container,items){
 container.replaceChildren();
 items.sort((a,b)=>b.started.localeCompare(a.started));
 for(const c of items){
 const peer=c.from===me.ID?c.to:c.from,u=people[peer];if(!u)continue;
 const row=el('div','','call-row'),who=el('div','','grow');
 const title=el('b',u.Name);who.append(title);
 const label=c.missed?'Missed':c.connected?'Connected':c.answered?'Answered':'Unanswered';
 const details=el('small',label+' · '+(c.video?'Video':'Voice')+' · '+new Date(c.started).toLocaleString());if(c.missed)details.className='missed';
 who.append(details);
 const redial=el('button',c.video?'Video':'Call');redial.disabled=!!unavailable[peer];redial.setAttribute('aria-label','Redial '+u.Name);
 redial.onclick=()=>{changeView('chats');openChat(peer);connect(start(peer,crypto.randomUUID(),c.video))};
 row.append(el('b',Array.from(u.Name)[0].toUpperCase(),'avatar tone'+peer%4),who,redial);container.append(row);
 }
 if(!container.children.length)container.append(el('p','No calls yet.','empty-list'));
}
async function showCalls(){const rows=await getCalls();if(view==='calls')callRows($('callList'),rows)}
$('navChats').onclick=()=>changeView('chats');
$('navContacts').onclick=()=>changeView('contacts');
$('navCalls').onclick=()=>changeView('calls');
$('navSettings').onclick=()=>{$('settings').hidden=!me.Business;$('appSettings').showModal()};
$('settings').addEventListener('click',()=>$('appSettings').close());
function applyTheme(dark){document.documentElement.dataset.theme=dark?'dark':'light';$('theme').textContent=dark?'Switch to light mode':'Switch to dark mode'}
applyTheme(localStorage.getItem('wapi-theme')==='dark');
$('theme').onclick=()=>{const dark=document.documentElement.dataset.theme!=='dark';localStorage.setItem('wapi-theme',dark?'dark':'light');applyTheme(dark)};
$('emoji').onclick=()=>{$('emojis').showModal()};
for(const emoji of ['😀','😊','😂','👍','🙏','❤️','🎉','✅','👋','🙂','🤝','📦','📅','📞','💡','⚠️']){
 const b=el('button',emoji);b.setAttribute('aria-label','Insert '+emoji);b.onclick=()=>{const e=$('textbox'),start=e.selectionStart,end=e.selectionEnd;e.setRangeText(emoji,start,end,'end');$('emojis').close();e.focus()};$('emojiGrid').append(b);
}
const dropArea=$('stream');
for(const event of ['dragenter','dragover'])dropArea.addEventListener(event,e=>{e.preventDefault();dropArea.classList.add('dragging')});
dropArea.addEventListener('dragleave',e=>{if(!dropArea.contains(e.relatedTarget))dropArea.classList.remove('dragging')});
dropArea.addEventListener('drop',e=>{e.preventDefault();dropArea.classList.remove('dragging');if(e.dataTransfer.files.length===1)send(e.dataTransfer.files[0]);else note('Choose one file at a time')});
$('send').onclick=()=>send();$('textbox').onkeydown=e=>{if(e.key==='Enter'&&!e.isComposing)send()};
$('attach').onclick=()=>$('file').click();$('file').onchange=()=>{const f=$('file').files[0];$('file').value='';if(f)send(f)};
$('more').onclick=()=>{
 const t=threads[active]||{};$('customerNote').value=t.Notes||'';
 const d=t.FollowUp?new Date(t.FollowUp):null;
 $('followUp').value=d&&!isNaN(d)?new Date(d.getTime()-d.getTimezoneOffset()*60000).toISOString().slice(0,16):'';
 $('pinChat').checked=!!t.Pinned;$('options').showModal()
};
$('saveDetails').onclick=async()=>{
 const id=active,raw=$('followUp').value;
 if(raw&&isNaN(new Date(raw))){note('Choose a valid date and time');return}
 $('saveDetails').disabled=true;
 try{await sendChange(id,{Notes:$('customerNote').value,FollowUp:raw?new Date(raw).toISOString():'',Pinned:$('pinChat').checked});$('options').close();note('Details saved')}
 finally{$('saveDetails').disabled=false}
};

$('block').onclick=async()=>{await sendChange(active,{Blocked:!threads[active].Blocked});$('options').close()};
$('stage').onchange=async()=>{await sendChange(active,{Status:$('stage').value});$('options').close()};
for(const b of document.querySelectorAll('[data-close]'))b.onclick=()=>b.closest('dialog').close();
$('quick').onclick=()=>{
 const items=replies.length?replies:['Thank you for your enquiry. Which model are you interested in?','I’ll check availability and get back to you.','Would you like a product demonstration?'];
 $('edit').value=items.join('\n');$('choices').replaceChildren();
 for(const text of items){const b=el('button',text);b.onclick=()=>{$('textbox').value=text;$('snippets').close();$('textbox').focus()};$('choices').append(b)}
 $('snippets').showModal()
};
$('save').onclick=async()=>{
 const a=$('edit').value.split('\n').map(x=>x.trim()).filter(Boolean);
 if(a.length>12||a.some(x=>Array.from(x).length>500)){alert('Use up to 12 replies, each under 501 characters.');return}
 await api('replies',JSON.stringify(a));replies=a;$('snippets').close();note(a.length?'Replies saved':'Default replies restored')
};
$('settings').onclick=async()=>{
 const v=await api('settings');$('info').textContent=[location.origin+'/v21.0','Phone ID  '+v.PhoneID,'Business ID  '+v.BusinessID,'Test token expires on server stop.'].join('\n');
 $('token').value=v.Token;
 $('subscribe').textContent=v.Enabled?'Disable':'Enable';
 $('event').textContent=v.Last?JSON.stringify(JSON.parse(v.Last),null,2):v.Enabled?'Challenge passed. Waiting for text.':'Disabled';
 if(!$('keys').open)$('keys').showModal();
};
$('refresh').onclick=()=>$('settings').onclick();
$('subscribe').onclick=async()=>{
 const button=$('subscribe');button.disabled=true;
 try{await api(button.textContent==='Enable'?'subscribe':'unsubscribe','');await $('settings').onclick()}
 catch(e){$('event').textContent=e.message}
 finally{button.disabled=false}
};
$('copy').onclick=async()=>{await navigator.clipboard.writeText($('token').value);$('copy').textContent='Copied'};
$('rotate').onclick=async()=>{if(confirm('Invalidate the current test token?')){await api('rotate','');$('token').value=(await api('settings')).Token;$('copy').textContent='Copy token'}};
$('closeKeys').onclick=()=>$('keys').close();$('keys').onclose=()=>{$('token').value='';$('event').textContent='';$('copy').textContent='Copy token'};
let call=null;
function signal(c,data){return api('signal?to='+c.to,JSON.stringify({...data,id:c.id}))}
function start(to,id,video,offer){
 cancelRecording();
 const c={to,id,video,offer};call=c;
 $('status').textContent=(offer?'Incoming ':'Calling ')+people[to].Name+(video?' · video':' · voice');
 $('answer').hidden=!offer;$('remote').hidden=!video;$('mute').hidden=true;$('mute').textContent='Mute';$('call').showModal();
 $('callTime').textContent='';
 c.timeout=setTimeout(()=>{if(call===c)hang()},45000);return c;
}
function hang(tell=true){
 const c=call;if(!c)return;call=null;clearTimeout(c.timeout);clearInterval(c.clock);
 c.pc?.close();c.stream?.getTracks().forEach(t=>t.stop());$('remote').srcObject=null;$('call').close();
 if(tell)signal(c,{end:true}).catch(()=>{});
}
async function connect(c){
 try{
 $('answer').hidden=true;
 const stream=await navigator.mediaDevices.getUserMedia({audio:true,video:c.video});
 if(call!==c){stream.getTracks().forEach(t=>t.stop());return}
 c.stream=stream;$('mute').hidden=false;
 const pc=c.pc=new RTCPeerConnection();stream.getTracks().forEach(t=>pc.addTrack(t,stream));
 pc.ontrack=e=>{if(call===c)$('remote').srcObject=e.streams[0]};
 pc.onconnectionstatechange=()=>{
 if(call!==c)return;
 if(pc.connectionState==='connected'){signal(c,{connected:true}).catch(()=>{});clearTimeout(c.timeout);$('status').textContent='Connected · '+people[c.to].Name;const startTime=Date.now();clearInterval(c.clock);const tick=()=>{const seconds=Math.floor((Date.now()-startTime)/1000);$('callTime').textContent=String(Math.floor(seconds/60)).padStart(2,'0')+':'+String(seconds%60).padStart(2,'0')};tick();c.clock=setInterval(tick,1000)}
 if(['failed','disconnected'].includes(pc.connectionState))hang();
 };
 if(c.offer)await pc.setRemoteDescription(c.offer);
 await pc.setLocalDescription(c.offer?await pc.createAnswer():await pc.createOffer());
 if(pc.iceGatheringState!=='complete')await new Promise(resolve=>{pc.onicegatheringstatechange=()=>{if(pc.iceGatheringState==='complete')resolve()};setTimeout(resolve,2500)});
 if(call===c)await signal(c,{desc:pc.localDescription,video:c.video});
 }catch(e){if(call===c){hang();note(e.message)}}
}
async function incoming(from,d){
 if(!d||typeof d.id!=='string'||!people[from])return;
 if(d.desc?.type==='offer'){
 if(call)return signal({to:from,id:d.id},{end:true});
 start(from,d.id,d.video===true,d.desc);return;
 }
 if(call?.id!==d.id||call.to!==from)return;
 if(d.end)hang(false);
 else if(d.desc?.type==='answer'&&call.pc){
 const c=call;await c.pc.setRemoteDescription(d.desc);
 if(call===c&&c.pc.connectionState!=='connected')$('status').textContent='Connecting · '+people[from].Name;
 }
}
async function showProfile(){
 if(!me.Business||!active)return;
 const u=people[active],t=threads[active]||{};
 $('profilePanel').hidden=false;$('app').classList.add('profile-open');
 $('profileName').textContent=u.Name;$('profileId').textContent=(u.Business?'Business':'Personal')+' · '+u.ID;
 $('profileAvatar').textContent=Array.from(u.Name)[0].toUpperCase();
 $('profileNote').value=t.Notes||'';
 const d=t.FollowUp?new Date(t.FollowUp):null;
 $('profileFollow').value=d&&!isNaN(d)?new Date(d.getTime()-d.getTimezoneOffset()*60000).toISOString().slice(0,16):'';
 $('profilePin').textContent=t.Pinned?'Unpin chat':'Pin chat';refreshProfileFiles();
 const id=active;const rows=await getCalls();if(id===active&&!$('profilePanel').hidden)callRows($('profileCalls'),rows.filter(c=>c.from===id||c.to===id))
}
function refreshProfileFiles(){
 const box=$('sharedFiles');box.replaceChildren();
 for(const m of historyList.filter(m=>m.File&&(m.From===active||m.To===active)).slice(-10).reverse()){
 const b=el('button',(m.Filename||m.File.toUpperCase())+' · '+day(m.Time),'file-row');
 b.onclick=async()=>{const a=el('a','');a.download=m.Filename||('wapi.'+m.File);a.href=URL.createObjectURL(await api('file?id='+m.ID));a.click();setTimeout(()=>URL.revokeObjectURL(a.href),5000)};box.append(b)
 }
 if(!box.children.length)box.append(el('p','No shared files yet.','empty-list'))
}
$('profileOpen').onclick=showProfile;
$('profileClose').onclick=()=>{$('profilePanel').hidden=true;$('app').classList.remove('profile-open')};
$('profileSave').onclick=async()=>{
 const id=active,raw=$('profileFollow').value;if(raw&&isNaN(new Date(raw))){note('Choose a valid date and time');return}
 $('profileSave').disabled=true;try{await sendChange(id,{Notes:$('profileNote').value,FollowUp:raw?new Date(raw).toISOString():''});note('Customer details saved')}finally{$('profileSave').disabled=false}
};
$('profilePin').onclick=async()=>{const id=active;await sendChange(id,{Pinned:!threads[id].Pinned});note('Conversation updated')};
$('audio').onclick=()=>connect(start(active,crypto.randomUUID(),false));
$('video').onclick=()=>connect(start(active,crypto.randomUUID(),true));
$('answer').onclick=()=>connect(call);$('end').onclick=()=>hang();$('call').oncancel=()=>hang();
$('mute').onclick=()=>{const a=call.stream.getAudioTracks()[0];a.enabled=!a.enabled;$('mute').textContent=a.enabled?'Mute':'Unmute'};
fetch('/mode').then(r=>r.json()).then(({saved})=>{
 $('notice').textContent=saved?'Saved on this PC · No end-to-end encryption':'Temporary chats · No end-to-end encryption';
 $('privacy').textContent=(saved?'Accounts, messages and files stay on this PC. ':'All accounts and chats clear at shutdown. ')+'No end-to-end encryption. Use fictional data only.';
});
poll();
