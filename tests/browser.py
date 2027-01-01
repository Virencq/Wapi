"""Run against an empty Wapi web pilot using Playwright and Chromium."""
from playwright.sync_api import sync_playwright,expect
import os, time
def wait_js(page,expr):
    until=time.monotonic()+12
    while not page.evaluate(expr):
        if time.monotonic()>until:raise AssertionError(expr)
        page.wait_for_timeout(100)
url='http://127.0.0.1:8080'
with sync_playwright() as p:
    browser=p.chromium.launch(executable_path=os.getenv('CHROMIUM'),args=['--use-fake-device-for-media-stream','--use-fake-ui-for-media-stream','--autoplay-policy=no-user-gesture-required'])
    def signup(name,biz=False):
        page=browser.new_page(viewport={'width':1100 if biz else 390,'height':750})
        page.set_default_timeout(9000)
        page.on('pageerror',lambda e:print(e))
        page.goto(url)
        page.fill('#namebox',name)
        page.fill('#password','test-only-123')
        if biz: page.check('#biz')
        page.click('#submitBtn')
        expect(page.locator('#who')).to_have_text(name)
        return page
    a=signup('Shop',True)
    b=signup('Pushpa')
    a.click('#list button')
    b.click('#list button')
    a.fill('#textbox','Hello')
    a.click('#send')
    expect(b.locator('#stream')).to_contain_text('Hello')
    b.fill('#textbox','नमस्ते')
    b.click('#send')
    expect(a.locator('#stream')).to_contain_text('नमस्ते')
    a.set_input_files('#file',{'name':'demo.pdf','mimeType':'application/pdf','buffer':b'%PDF-1.4\n'})
    with b.expect_download() as d:b.click('#stream button')
    assert d.value.path().read_bytes()==b'%PDF-1.4\n'
    a.click('#settings')
    expect(a.locator("#keys")).to_be_visible()
    key=a.input_value('#token')
    a.click('#closeKeys')
    res=a.request.post(url+'/v21.0/10001/messages',headers={'Authorization':'Bearer '+key},data={'messaging_product':'whatsapp','type':'text','to':'10002','text':{'body':'API reply'}})
    assert res.ok,(res.status,res.text())
    expect(b.locator('#stream')).to_contain_text('API reply')
    print('Signup, mobile chat, file download and API passed',flush=True)
    for mode in ['audio','video']:
        a.click('#'+mode)
        b.click('#answer')
        if os.getenv('SIGNAL_ONLY')=='1':
            wait_js(a,"call?.pc?.remoteDescription?.type==='answer'")
            wait_js(b,"call?.pc?.remoteDescription?.type==='offer'")
            print(mode,'signalling only, media not verified')
        else:
            expect(a.locator('#status')).to_contain_text('Connected',timeout=14000)
            expect(b.locator('#status')).to_contain_text('Connected')
            wait_js(b,"document.querySelector('#remote').currentTime > 0")
        a.click('#mute')
        b.click('#end')
        expect(a.locator('#call')).to_be_hidden()
        print(mode,'passed',flush=True)
    a.click('#exit')
    a.click('#toggle')
    a.fill('#namebox','Shop')
    a.fill('#password','test-only-123')
    a.click('#submitBtn')
    expect(a.locator('#who')).to_have_text('Shop')
    print('Login passed')
    browser.close()
