"""Run only against a temporary Synapse instance created by this script."""
from http.server import HTTPServer, BaseHTTPRequestHandler
import hashlib,hmac,json,os,pathlib,queue,secrets,shutil,subprocess,sys,tempfile,threading,time
from urllib.request import Request,urlopen
from urllib.error import HTTPError
from urllib.parse import parse_qs,urlsplit,quote
from contextlib import ExitStack
root=pathlib.Path(__file__).resolve().parents[1]
mx='http://127.0.0.1:8008'
api='http://127.0.0.1:8787/v21.0/'
def call(url,data=None,token='',method=None):
    headers={'Content-Type':'application/json','Authorization':'Bearer '+token}
    if not token:del headers["Authorization"]
    req=Request(url,None if data is None else json.dumps(data).encode(),headers,method=method)
    with urlopen(req,timeout=15) as res:return json.load(res)
def wait(url,p):
    for _ in range(150):
        if p.poll()!=None:raise RuntimeError('process stopped')
        try:return call(url)
        except OSError:time.sleep(.2)
    raise RuntimeError('startup timeout')
def account(name):
    pw=secrets.token_urlsafe()
    subprocess.run(['register_new_matrix_user','-c','homeserver.yaml','--no-admin','-u',name,'-p',pw,mx],check=True)
    return call(base+'login',{'type':'m.login.password','identifier':{'type':'m.id.user','user':name},'password':pw})['access_token']
def stop(p):
    p.terminate();p.wait(timeout=15)
events=queue.Queue()
class Sink(BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_GET(self):
        q=parse_qs(urlsplit(self.path).query)
        assert q['hub.verify_token']==[config['VerifyToken']]
        self.send_response(200);self.end_headers();self.wfile.write(q['hub.challenge'][0].encode())
    def do_POST(self):
        raw=self.rfile.read(int(self.headers['content-length']))
        sig='sha256='+hmac.new(config['AppSecret'].encode(),raw,hashlib.sha256).hexdigest()
        assert hmac.compare_digest(sig,self.headers['X-Hub-Signature-256'])
        events.put(json.loads(raw));self.send_response(200);self.end_headers()
base=mx+'/_matrix/client/v3/'
with tempfile.TemporaryDirectory() as tmp,ExitStack() as stack:
    os.chdir(tmp);stack.callback(os.chdir,root)
    binary=pathlib.Path(tmp)/('wapi.exe' if os.name=='nt' else 'wapi')
    subprocess.run(['go','build','-buildvcs=false','-o',str(binary),'./cmd/wapi'],cwd=root,check=True)
    server=[sys.executable,'-m','synapse.app.homeserver','--config-path','homeserver.yaml']
    subprocess.run(server+['--generate-config','--server-name','localhost','--report-stats=no'],check=True)
    with open('homeserver.yaml','a') as f:f.write('\nfederation_domain_whitelist: []\nsuppress_key_server_warning: true\n')
    p=subprocess.Popen(server);stack.callback(stop,p);wait(mx+'/_matrix/client/versions',p)
    bot=account('sales');user=account('customer')
    room=call(base+'createRoom',{'preset':'private_chat','invite':['@customer:localhost']},bot)['room_id']
    path=base+'rooms/'+quote(room,safe='')+'/'
    call(path+'join',{},user)
    sink=HTTPServer(('127.0.0.1',0),Sink);stack.callback(sink.server_close)
    threading.Thread(target=sink.serve_forever,daemon=True).start();stack.callback(sink.shutdown)
    config=dict(PhoneID='123',BusinessID='456',Phone='15550100000',Name='Pilot',Server=mx,Bot='@sales:localhost',MatrixToken=bot,
        Customers={'15550100001':dict(Room=room,User='@customer:localhost')},Callback='http://127.0.0.1:%d/hook'%sink.server_port,
        Token=secrets.token_urlsafe(),AppSecret=secrets.token_urlsafe(),VerifyToken=secrets.token_urlsafe())
    os.mkdir('local',0o700)
    pathlib.Path('local/config.json').write_text(json.dumps(config))
    p=subprocess.Popen([str(binary)]);stack.callback(stop,p);wait('http://127.0.0.1:8787/health',p)
    key=config['Token']
    assert call(api+'456/phone_numbers',token=key)['data'][0]['id']=='123'
    assert call(api+'456/subscribed_apps',{},key)['success']
    for i in range(100):
        if pathlib.Path('local/456-123.cursor').exists():break
        time.sleep(.1)
    else:raise RuntimeError('subscription not ready')
    msg={'messaging_product':'whatsapp','type':'text','to':'15550100001','text':{'body':'Order received'}}
    eid=call(api+'123/messages',msg,key)['messages'][0]['id']
    assert call(path+'event/'+quote(eid,safe=''),token=user)['content']['body']=='Order received'
    call(path+'send/m.room.message/1',{'msgtype':'m.text','body':'नमस्ते'},user,'PUT')
    assert events.get(timeout=15)['entry'][0]['changes'][0]['value']['messages'][0]['text']['body']=='नमस्ते'
    call(path+'state/m.room.encryption/',{'algorithm':'m.megolm.v1.aes-sha2'},bot,'PUT')
    try:call(api+'123/messages',msg,key)
    except HTTPError as ex:assert ex.code==403
    else:raise AssertionError('Encrypted room was not blocked')
    print('PASS: real Matrix text round trip, subscription, signature and encrypted room rejection')
