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
$('exit').onclick=async()=>{hang();await api('logout','');location.reload()};
function el(tag,text,cls){const e=document.createElement(tag);e.textContent=text;if(cls)e.className=cls;return e}
function contacts(){
 $('list').replaceChildren();$('hint').hidden=Object.keys(people).length>1;
 for(const u of Object.values(people)){
 if(u.ID===me.ID||!u.Name.toLowerCase().includes($('filter').value.toLowerCase()))continue;
 const btn=el('button','',active===u.ID?'active':''),label=el('span',u.Name);
 const last=historyList.findLast(m=>m.From===u.ID||m.To===u.ID);
 label.append(el('small',last?(last.Text.slice(0,25)||last.File.toUpperCase()):(u.Business?'Business':'Personal')+' · '+u.ID));
 btn.append(el('b',Array.from(u.Name)[0].toUpperCase(),'avatar'),label);btn.onclick=()=>openChat(u.ID);$('list').append(btn);
 }
}
function openChat(id){
 active=id;$('textbox').value='';$('app').classList.add('open');$('empty').hidden=true;
 for(const k of ['top','bar','stream'])$(k).hidden=false;
 $('peer').textContent=people[id].Name;$('number').textContent=(people[id].Business?'Business':'Personal')+' · '+id;
 $('stream').replaceChildren();historyList.forEach(render);contacts();
}
function render(m){
 if(!active||(m.From!==active&&m.To!==active))return;
 const b=el('div',m.Text,'bubble'+(m.From===me.ID?' mine':''));
 if(m.File){
 const button=el('button','Download '+m.File.toUpperCase());
 button.onclick=async()=>{const a=el('a','');a.download='wapi.'+m.File;a.href=URL.createObjectURL(await api('file?id='+m.ID));a.click();setTimeout(()=>URL.revokeObjectURL(a.href),5000)};
 b.append(button);
 }
 b.append(el('small',new Date(m.Time).toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'})));
 $('stream').append(b);$('stream').scrollTop=$('stream').scrollHeight;
}
$('back').onclick=()=>$('app').classList.remove('open');$('filter').oninput=contacts;
async function poll(){
 if(busy)return;busy=true;
 try{
 const s=await api('state?since='+cursor);
 if(!me){me=s.me;$('login').hidden=true;$('app').hidden=false;$('who').textContent=me.Name;$('role').textContent=(me.Business?'Business':'Personal')+' · '+me.ID;$('settings').hidden=!me.Business}
 const changed=Object.keys(people).length!==Object.keys(s.people).length;
 people=s.people;cursor=s.cursor;historyList.push(...s.messages);s.messages.forEach(render);
 if(changed||s.messages.length)contacts();
 for(const sig of s.signals||[])await incoming(sig.from,sig.data);
 }catch(e){if(!me)$('login').hidden=false;else note(e.message)}finally{busy=false}
}
async function send(file){
 const text=$('textbox').value;if(!file&&!text.trim())return;
 const to=active;await api('send?to='+to+(file?'&file':''),file||text);
 if(!file&&active===to&&text===$('textbox').value)$('textbox').value='';
 await poll();
}
$('send').onclick=()=>send();$('textbox').onkeydown=e=>{if(e.key==='Enter'&&!e.isComposing)send()};
$('attach').onclick=()=>$('file').click();$('file').onchange=()=>{const f=$('file').files[0];$('file').value='';if(f)send(f)};
$('settings').onclick=async()=>{
 const v=await api('settings');$('info').textContent=location.origin+'/v21.0 · Phone ID '+v.PhoneID+' · Business ID '+v.BusinessID+' · Test token expires on server stop.';
 $('token').value=v.Token;$('keys').showModal();
};
$('copy').onclick=async()=>{await navigator.clipboard.writeText($('token').value);$('copy').textContent='Copied'};
$('rotate').onclick=async()=>{if(confirm('Invalidate the current test token?')){await api('rotate','');$('token').value=(await api('settings')).Token;$('copy').textContent='Copy token'}};
$('closeKeys').onclick=()=>$('keys').close();$('keys').onclose=()=>{$('token').value='';$('copy').textContent='Copy token'};
let call=null;
function signal(c,data){return api('signal?to='+c.to,JSON.stringify({...data,id:c.id}))}
function start(to,id,video,offer){
 const c={to,id,video,offer};call=c;
 $('status').textContent=(offer?'Incoming ':'Calling ')+people[to].Name+(video?' · video':' · voice');
 $('answer').hidden=!offer;$('remote').hidden=!video;$('mute').hidden=true;$('mute').textContent='Mute';$('call').showModal();
 c.timeout=setTimeout(()=>{if(call===c)hang()},45000);return c;
}
function hang(tell=true){
 const c=call;if(!c)return;call=null;clearTimeout(c.timeout);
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
 if(pc.connectionState==='connected'){clearTimeout(c.timeout);$('status').textContent='Connected · '+people[c.to].Name}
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
$('audio').onclick=()=>connect(start(active,crypto.randomUUID(),false));
$('video').onclick=()=>connect(start(active,crypto.randomUUID(),true));
$('answer').onclick=()=>connect(call);$('end').onclick=()=>hang();$('call').oncancel=()=>hang();
$('mute').onclick=()=>{const a=call.stream.getAudioTracks()[0];a.enabled=!a.enabled;$('mute').textContent=a.enabled?'Mute':'Unmute'};
poll();setInterval(()=>{if(me)poll()},800);
