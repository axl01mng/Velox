"""Desktop layout regression test. Run after npm run build with Playwright for Python."""
import re
import sys
from pathlib import Path
from shutil import which
from urllib.parse import urlparse

from playwright.sync_api import expect, sync_playwright


SITE = Path(__file__).resolve().parents[1] / 'site'
SIZES = [(1314, 926), (1210, 680), (980, 621), (820, 550), (640, 480), (620, 400), (590, 390)]
BRIDGE = """
localStorage.setItem('velox.prefs', JSON.stringify({auto:false,live:false,reduce:true}));
localStorage.setItem('velox.history', JSON.stringify(Array.from({length:100}, (_,i)=>({
    t:Date.now()-i*60000,profile:0,active:i%2===0,down:142,up:83,ping:18,jitter:2
}))));
let state={active:false,config:{}};
const session=(id,target)=>({id,end:id+2700000,target,count:2700,lost:11,median:24,p95:41,max:312,spikes:12,worst:id+840000,outage:0,
    series:Array.from({length:120},(_,i)=>i===60?-1:i%17===0?95:22+i%5),losses:Array.from({length:120},(_,i)=>i===60?11:0)});
localStorage.setItem('velox.sessions', JSON.stringify([session(Date.now()-9000000,'cs2.exe')]));
window.calls=[];window.pending={id:0};window.pingMs=20;
window.analysis={apps:[
    {name:'Sauvegarde <b> & Cie.exe',up:8400,down:120,limit:true},{name:'OneDrive.exe',up:2100,down:40,limit:true},
    {name:'svchost.exe',up:310,down:900,limit:false},{name:'chrome.exe',up:240,down:14200,limit:true},
    {name:'',up:90,down:20,limit:false},{name:'VeryLongName'.repeat(12)+'.exe',up:60,down:10,limit:true},
    {name:'steam.exe',up:12,down:5100,limit:true},{name:'System',up:4,down:3,limit:false}]};
const names=['OneDrive.exe', 'Discord.exe', 'VeryLongName'.repeat(18)+'.exe',
             ...Array.from({length:80}, (_,i)=>'Game'+i+'.exe')];
window.runtime={WindowSetTitle(){},EventsOn(name,f){window['on_'+name]=f},ClipboardSetText:async text=>{window.copied=text;return true}};
window.go={main:{Desktop:{
    Status:async()=>({...state,...(window.newGame?{game:window.newGame}:{})}),
    Ping:async()=>({code:200,ms:document.querySelector('#up.measuring')?140:state.active?Math.round(window.pingMs/2):window.pingMs}),
    Link:async()=>({kind:'wifi',mbps:866}),
    Router:async()=>({code:200,ms:window.weakWifi&&document.querySelector('#up.measuring')?117:3}),
    SetOptions:async o=>{window.options=o},
    SetLanguage:async code=>{window.calls.push('language '+code)},
    GameSeen:async()=>{window.calls.push('seen');window.newGame=''},
    Hours:async()=>window.hours||[],
    EraseHours:async()=>{window.hours=[]},
    Startup:async()=>window.startup||'off',
    SetStartup:async on=>{window.calls.push('startup '+on);return window.startup=on?'on':'off'},
    Wifi:async()=>window.radio||{state:'ok',signal:48,band:'2.4',mbps:72},
    Inspect:async()=>window.analysis,
    SetTracking:async on=>{window.calls.push('track '+on)},
    Report:async()=>window.pending,
    ReportSaved:async id=>{window.calls.push('saved '+id);window.pending={id:0}},
    CheckUpdate:async()=>window.proposedTag || '',
    InstallUpdate:async tag=>{window.requestedTag=tag;return 'signature'},
    Apps:async()=>({names:[...names,'cs2.exe']}),
    Detect:async()=>({games:[2,6],apps:[0,1,2,3,4,5,6,7,8]}),
    Start:async config=>{window.calls.push('start');window.started=config;return state={config,active:true,until:Date.now()+3600000}},
    Stop:async()=>{
        window.calls.push('stop');
        if(window.reportNext){window.reportNext=false;window.pending=session(Date.now()-3000000,'Discord.exe')}
        return state={active:false,config:{}};
    }
}}};
"""
CHECK = """
() => {
    const failures=[];
    const doc=document.documentElement;
    if(doc.scrollWidth>innerWidth+1 || doc.scrollHeight>innerHeight+1)failures.push('page');
    const root=document.querySelector('dialog[open]') || document;
    for(const node of root.querySelectorAll('button,a,summary,input,select')){
        const r=node.getBoundingClientRect();
        if(!r.width || !r.height)continue;
        // The list of open programs is meant to scroll.
        const body=node.closest('.pickList')&&node.closest('.dialogBody').getBoundingClientRect();
        if(body && (r.bottom>body.bottom || r.top<body.top))continue;
        const center=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);
        if(r.left< -1 || r.right>innerWidth+1 || r.top< -1 || r.bottom>innerHeight+1 ||
           !node.contains(center)) failures.push(node.id || node.outerHTML.slice(0,100));
    }
    return failures;
}
"""


def check_sizes(page):
    for w, h in SIZES:
        page.set_viewport_size(dict(width=w, height=h))
        # Wait for the list's ResizeObserver and subsequent layout.
        page.evaluate('new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done(true))))')
        errors = page.evaluate(CHECK)
        assert not errors, (page.url, w, h, errors)


def features(page):
    """Session reports, traffic analysis, extra programs and their messages."""
    find = page.locator
    page.keyboard.press('Control+4')
    check_sizes(page)
    find('#historique [data-action=sessions]').click()
    expect(find('#modal')).to_contain_text('Counter-Strike 2')
    expect(find('.sessionChart rect')).to_have_count(120)
    check_sizes(page)
    find('[data-action=copySession]').click()
    expect(find('[data-action=copySession]')).to_have_text('Copié')
    assert 'Médiane : 24 ms' in page.evaluate('window.copied')
    find('#trackSessions').uncheck()
    assert page.evaluate("window.calls.at(-1)") == 'track false'
    find('#trackSessions').check()
    page.keyboard.press('Escape')

    page.keyboard.press('Control+2')
    check_sizes(page)
    find('#appList input[value="0"]').uncheck()
    find('#optimisation [data-action=traffic]').click()
    check_sizes(page)
    find('[data-action=startTraffic]').click()
    expect(find('.trafficTable tbody tr')).to_have_count(8)
    expect(find('.trafficTable tbody tr').first).to_contain_text('Sauvegarde <b> & Cie')
    expect(find('.trafficTable')).to_contain_text('8,4 Mbit/s')
    for w, h in SIZES:
        page.set_viewport_size(dict(width=w, height=h))
        # A very long name must not push the rates out of the message.
        assert page.evaluate("(()=>{const b=document.querySelector('.dialogBody');return b.scrollWidth<=b.clientWidth})()"), (w, h)
    # Windows services and idle programs cannot be limited.
    expect(find('.trafficTable tbody tr').nth(2).locator('button')).to_have_count(0)
    find('.trafficTable tbody tr').nth(0).locator('button').click()
    expect(find('.trafficTable tbody tr').nth(0)).to_contain_text('Limité')
    find('.trafficTable tbody tr').nth(1).locator('button').click()
    page.keyboard.press('Escape')
    expect(find('#moreApps .stepTag')).to_have_text('1')
    check_sizes(page)
    find('#moreApps').click()
    expect(find('.pickList input:checked')).to_have_count(1)
    for name in ('Game0.exe', 'Game1.exe', 'Game2.exe'):
        find(f'.pickList input[value="{name}"]').check()
    expect(find('.pickList input[value="Game3.exe"]')).to_be_disabled()
    find('.pickList input[value="Game0.exe"]').uncheck()
    find('[data-action=saveExtra]').click()
    expect(find('#moreApps .stepTag')).to_have_text('3')
    find('#optimisation .boostBtn').click()
    expect(find('#modal .summary')).to_contain_text('Sauvegarde <b> & Cie, Game1, Game2')
    page.keyboard.press('Escape')
    saved = page.evaluate("JSON.parse(localStorage.getItem('velox.options'))")
    assert saved['extra'] == ['Sauvegarde <b> & Cie.exe', 'Game1.exe', 'Game2.exe'] and 0 in saved['apps'], saved


def focus_marking(page):
    """The analysis confirms the marking, and the session report follows."""
    find = page.locator
    for state, label in (('none', 'Marquage absent'), ('ok', 'Marquage confirmé')):
        page.evaluate("state=>{window.analysis.focus={state,udp:state==='ok'?98:0,tcp:-1}}", state)
        find('#focus [data-action=traffic]').click()
        find('[data-action=startTraffic]').click()
        expect(find('#modal')).to_contain_text(label)
        expect(find('.trafficTable button')).to_have_count(0)
        page.keyboard.press('Escape')
        expect(find('#focusSummary')).to_contain_text(label)
    check_sizes(page)
    page.evaluate('window.reportNext=true')
    find('[data-action=stopFocus]').click()
    expect(find('#toast')).to_contain_text('Session terminée · 24 ms')
    check_sizes(page)
    assert page.evaluate("window.calls.at(-1)").startswith('saved ')
    find('#toast [data-action=sessions]').click()
    expect(find('#sessionPick option')).to_have_count(2)
    expect(find('#sessionPick')).to_contain_text('Discord')
    check_sizes(page)
    find('#sessionPick').select_option('1')
    expect(find('#sessionPick')).to_have_value('1')
    page.keyboard.press('Escape')


def guided(browser):
    """Guided comparison with a simulated clock: one activation, always undone."""
    page, errors = open_page(browser, clock=True)
    find = page.locator
    page.keyboard.press('Control+4')
    find('#historique [data-action=compare]').click()
    check_sizes(page)
    page.evaluate('window.pingMs=80')
    find('[data-action=startCompare]').click()
    expect(find('.steps i')).to_have_count(4)
    expect(find('#compareStep')).to_have_text('Mesure 1 sur 4 · Sans boost')
    check_sizes(page)
    for _ in range(60):
        page.clock.run_for(2500)
        if find('.compareTable').count():
            break
    expect(find('#modal .verdict')).to_contain_text('Gain mesuré')
    expect(find('.compareTable')).to_contain_text('80 ms')
    check_sizes(page)
    calls = page.evaluate("window.calls.filter(c=>c!=='track true')")
    assert calls == ['track false', 'start', 'stop'], calls
    assert page.evaluate("window.calls.at(-1)") == 'track true'
    page.keyboard.press('Escape')
    # Closing the message during the boosted phase removes the boost.
    page.evaluate('window.calls=[]')
    find('#historique [data-action=compare]').click()
    find('[data-action=startCompare]').click()
    for _ in range(20):
        page.clock.run_for(2500)
        if 'start' in page.evaluate('window.calls'):
            break
    page.keyboard.press('Escape')
    page.clock.run_for(500)
    page.wait_for_function("window.calls.includes('stop')")
    assert page.evaluate("window.calls.filter(c=>c==='start').length") == 1
    expect(find('#badge')).to_have_text('Inactif')
    assert not errors, errors


def open_page(browser, clock=False, lang='fr', script=''):
    page = browser.new_page()
    if clock:
        page.clock.install()
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    # Serve only the built resources. No network test or Windows action runs.
    def resource(route):
        path = urlparse(route.request.url)
        file = SITE / (Path(path.path).name or ('index.html' if lang == 'fr' else 'en/index.html'))
        if path.hostname == 'speed.cloudflare.com':
            size = int(path.query.split('=')[1]) if path.path == '/__down' else 0
            route.fulfill(body=b'x' * size, headers={'access-control-allow-origin': '*'})
            return
        if path.hostname == 'velox.test' and file.is_file():
            route.fulfill(path=file)
        else:
            route.abort()

    page.route('**/*', resource)
    page.add_init_script(BRIDGE + script)
    page.goto('http://velox.test/')
    page.evaluate('document.fonts.ready')
    expect(page.locator('#accueil')).to_be_visible()
    return page, errors


DAYS = """
const start=Math.floor(Date.now()/3600000)-24*6;
window.hours=Array.from({length:24*6},(_,i)=>{
    const h=new Date((start+i)*3600000).getHours(),bad=h>=20&&h<23;
    return {h:start+i,n:58,median:bad?64:21,late:bad?18:0,lost:bad?3:0,home:bad?1:0};
});
"""


def background(browser):
    """Settings, router diagnosis, difficult hours and game proposals."""
    page, errors = open_page(browser)
    find = page.locator
    default = {'tray': True, 'keep': False, 'suggest': True, 'watch': False, 'games': [], 'skip': [], 'up': 83000, 'down': 142000}
    assert page.evaluate('window.options') == default
    # Both groups of settings fit everywhere, and are saved together.
    page.keyboard.press('Control+,')
    find('#pref-limited').check()
    check_sizes(page)
    find('#tab-app').click()
    expect(find('#pref-auto')).to_be_hidden()
    check_sizes(page)
    find('#pref-tray').uncheck()
    expect(find('#pref-keep')).to_be_disabled()
    find('#pref-tray').check()
    find('#pref-keep').check()
    find('#tab-app').press('ArrowLeft')
    expect(find('#pref-auto')).to_be_visible()
    find('[data-action=save]').click()
    assert page.evaluate('window.options') == {**default, 'keep': True}
    # A test without any real transfer: the upload phase is slow by design.
    for weak, title in ((False, 'vient de la ligne'), (True, 'vient de chez vous')):
        page.evaluate(f'window.weakWifi={str(weak).lower()}')
        find('#accueil .testBtn').click()
        expect(find('#toast')).to_be_visible(timeout=20000)
        expect(find('#toast')).to_contain_text('Test terminé')
        find('#lastTest').click()
        expect(find('#modal .origin')).to_contain_text(title)
        check_sizes(page)
        find('[data-action=copyResult]').click()
        assert title in page.evaluate('window.copied')
        page.keyboard.press('Escape')
    saved = page.evaluate("JSON.parse(localStorage.getItem('velox.history'))[0].box")
    assert saved['idle'] == 3 and saved['up'] == 117, saved
    # Difficult hours: empty, then six measured days.
    page.keyboard.press('Control+4')
    check_sizes(page)
    find('[data-action=hours]').click()
    check_sizes(page)
    find('#watchHours').check()
    assert page.evaluate('window.options.watch && window.options.keep')
    page.keyboard.press('Escape')
    page.evaluate(DAYS)
    find('[data-action=hours]').click()
    expect(find('#modal .summary')).to_contain_text('entre 20 h et 23 h')
    expect(find('#modal .summary')).to_contain_text('vient de la ligne')
    expect(find('#watchHours')).to_be_checked()
    check_sizes(page)
    find('[data-action=copyHours]').click()
    assert '20 h · 36 % de minutes difficiles' in page.evaluate('window.copied')
    find('[data-action=eraseHours]').click()
    expect(find('.hoursChart')).to_have_count(0)
    page.keyboard.press('Escape')
    # A game starts: Velox proposes, and only a confirmation turns Focus on.
    page.evaluate("window.newGame='cs2.exe';window.calls=[]")
    expect(find('#toast')).to_contain_text('Counter-Strike 2 est ouvert', timeout=12000)
    check_sizes(page)
    find('#toast [data-action=focusGame]').click()
    expect(find('#confirmTarget')).to_have_text('cs2.exe')
    assert page.evaluate('window.calls') == ['seen'], page.evaluate('window.calls')
    check_sizes(page)
    find('[data-action=apply]').click()
    expect(find('#focusState')).to_contain_text('Actif')
    find('[data-action=stopFocus]').click()
    expect(find('[data-action=startFocus]')).to_be_enabled()
    # A click on the Windows notification leads to the same confirmation.
    page.keyboard.press('Control+1')
    page.evaluate("window.newGame='cs2.exe';window.on_wake('notice')")
    expect(find('#confirmTarget')).to_have_text('cs2.exe')
    page.keyboard.press('Escape')
    # The game server appears in the analysis.
    page.evaluate("window.analysis.server={app:'cs2.exe',state:'ok',ms:34};window.analysis.focus={state:'ok',udp:98,tcp:97}")
    find('#focus [data-action=traffic]').click()
    find('[data-action=startTraffic]').click()
    expect(find('#modal')).to_contain_text('Serveur de jeu · 34 ms')
    expect(find('#modal')).to_contain_text('98 % en UDP')
    check_sizes(page)
    page.keyboard.press('Escape')
    # Changing the language reloads the page, without a new startup test.
    page.keyboard.press('Control+,')
    find('#tab-app').click()
    find('#pref-lang').select_option('en')
    page.evaluate('window.before=true')
    find('[data-action=save]').click()
    page.wait_for_function('!window.before')
    expect(find('#accueil h1')).to_have_count(1)
    assert page.evaluate("sessionStorage.getItem('velox.reload')") is None
    assert not errors, errors


FRENCH = r"""
() => {
    const found=[],walk=document.createTreeWalker(document.body,NodeFilter.SHOW_ELEMENT|NodeFilter.SHOW_TEXT);
    const bad=/[àâçéèêëîïôùûœ’«»]|\b(le|la|les|des|du|et|avec|sans|pour|sur|votre|une|est)\b/i;
    const allowed=/^(Français|Langue|µTorrent)$/;
    for(let n;n=walk.nextNode();){
        const texts=n.nodeType===3?[n.data]:['title','aria-label','placeholder','aria-valuetext'].map(a=>n.getAttribute(a));
        if(/^(SCRIPT|STYLE)$/.test((n.nodeType===3?n.parentNode:n).nodeName))continue;
        for(const t of texts)if(t&&bad.test(t)&&!allowed.test(t.trim())&&!t.includes('Sauvegarde'))found.push(t.trim());
    }
    return [document.title,...found].filter((t,i)=>i||bad.test(t)).slice(1);
}
"""


def english(browser):
    """Every page and message in English, at every size."""
    page, errors = open_page(browser, lang='en')
    find = page.locator

    def check():
        check_sizes(page)
        left = page.evaluate(FRENCH)
        assert not left, left

    def dialog(selector, then=None):
        find(selector).first.click()
        if then:
            find(then).first.click()
        expect(find('#dialog')).to_be_visible()
        check()
        page.keyboard.press('Escape')

    expect(page).to_have_title('Velox • Dashboard')
    check()
    for selector in ('#down', '#up', '#ping', '#jitter', '#source', '[data-action=profiles]', '#download', '#accueil .boostBtn'):
        dialog(selector)
    page.keyboard.press('Control+,')
    expect(find('#pref-auto')).to_be_visible()
    check()
    find('#tab-app').click()
    expect(find('#pref-lang')).to_have_value('en')
    check()
    find('#tab-measures').click()
    find('#pref-limited').check()
    find('[data-action=save]').click()
    find('#accueil .testBtn').click()
    expect(find('#up.measuring')).to_have_count(1, timeout=20000)
    check()
    expect(find('#toast')).to_be_visible(timeout=20000)
    expect(find('#toast')).to_contain_text('Test finished')
    check()
    find('#lastTest').click()
    expect(find('#modal .origin')).to_contain_text('The slowdown comes from the line')
    check()
    page.keyboard.press('Escape')
    page.keyboard.press('Control+2')
    check()
    dialog('#optimisation [data-action=tips]')
    dialog('#moreApps')
    page.evaluate("window.analysis.server={app:'cs2.exe',state:'silent',ms:0}")
    find('#optimisation [data-action=traffic]').click()
    check()
    find('[data-action=startTraffic]').click()
    expect(find('.trafficTable')).to_contain_text('8.4 Mbit/s')
    check()
    page.keyboard.press('Escape')
    page.keyboard.press('Control+3')
    check()
    dialog('#focus [data-action=rules]')
    page.evaluate("window.newGame='cs2.exe';window.on_wake('notice')")
    expect(find('#confirmTarget')).to_have_text('cs2.exe')
    check()
    find('[data-action=apply]').click()
    expect(find('#focusState')).to_contain_text('On')
    check()
    page.evaluate("window.analysis.focus={state:'ok',udp:98,tcp:97}")
    find('#focus [data-action=traffic]').click()
    find('[data-action=startTraffic]').click()
    expect(find('#modal')).to_contain_text('98% in UDP')
    check()
    page.keyboard.press('Escape')
    page.keyboard.press('Control+1')
    check()
    page.evaluate('window.reportNext=true')
    find('#accueil .boostBtn').click()
    expect(find('#toast')).to_contain_text('Session over')
    check()
    page.keyboard.press('Control+4')
    check()
    dialog('#historique [data-action=sessions]')
    dialog('#historique [data-action=compare]')
    dialog('#clear')
    page.evaluate(DAYS)
    dialog('#historique [data-action=hours]')
    assert not errors, errors


# A finished session with one moment of each kind, and tests fit for the report.
MOMENTS = """
(()=>{
    const now=Date.now(),causes=['up','up','line','down','home','','other','up'];
    const stored=JSON.parse(localStorage.getItem('velox.sessions'));
    Object.assign(stored[0],{cause:'up',place:'line',outage:9000,moments:causes.map((cause,i)=>({
        at:now-8800000+i*100000,lasts:i===4?0:i===2?9000:2000,ms:i===2?-1:140+i,lost:[0,1,4,2][i%4],
        up:cause===''?-1:cause==='up'?18400:120,down:cause===''?-1:cause==='down'?284000:400,cause}))});
    localStorage.setItem('velox.sessions',JSON.stringify(stored));
    localStorage.setItem('velox.history',JSON.stringify(Array.from({length:30},(_,i)=>({
        t:now-i*7000000,profile:0,active:false,kind:'full',down:287,up:18,ping:18,jitter:2,loadedDown:34,loadedUp:96,brief:false,
        link:{kind:'wifi',mbps:866},box:{count:40,missed:0,idle:3,down:4,up:5},source:'icmp'}))));
})()
"""
WORDS = {
    'fr': dict(blocked='Bloqué par Windows', refused='n’a pas accepté', dim='Signal faible', none='Pas de Wi-Fi', moments='Gros envoi de ce PC',
               plan='57 % des 500 Mbit/s', title='Velox - Suivi de connexion ', report='Suivi de la connexion Internet', cut='(9 s)'),
    'en': dict(blocked='Blocked by Windows', refused='did not accept', dim='Weak signal', none='No Wi-Fi', moments='Large upload from this PC',
               plan='57% of the 500 Mbit/s', title='Velox - Connection report ', report='Internet connection report', cut='(9 s)'),
}


def extras(browser):
    """Start with Windows, own games, causes of spikes, Wi-Fi and the provider report."""
    for lang in ('fr', 'en'):
        extras_in(browser, lang)
    quiet(browser)


def extras_in(browser, lang):
    page, errors = open_page(browser, lang=lang)
    find, words = page.locator, WORDS[lang]
    page.evaluate(MOMENTS)
    # The bridge writes its own data again when the page loads.
    page.add_init_script(MOMENTS)
    page.reload()

    def check():
        check_sizes(page)
        left = page.evaluate(FRENCH) if lang == 'en' else []
        assert not left, left

    def app_settings():
        page.keyboard.press('Control+,')
        find('#tab-app').click()

    # Start with Windows: off by default, tied to the icon, kept by Windows.
    app_settings()
    expect(find('#pref-startup')).to_be_enabled()
    expect(find('#pref-startup')).not_to_be_checked()
    find('#pref-startup').check()
    find('#pref-tray').uncheck()
    expect(find('#pref-startup')).to_be_disabled()
    expect(find('#pref-startup')).not_to_be_checked()
    find('#pref-tray').check()
    find('#pref-startup').check()
    find('[data-action=save]').click()
    page.wait_for_function("window.calls.includes('startup true')")
    app_settings()
    expect(find('#pref-startup')).to_be_checked()
    # Saving without any change leaves Windows alone.
    page.evaluate('window.calls=[]')
    find('[data-action=save]').click()
    expect(find('#dialog')).to_be_hidden()
    assert not page.evaluate("window.calls.some(c=>c.startsWith('startup'))")
    page.evaluate("window.startup='blocked';window.go.main.Desktop.SetStartup=async()=>'blocked'")
    app_settings()
    expect(find('#pane-app')).to_contain_text(words['blocked'])
    check()
    find('#pref-startup').check()
    find('[data-action=save]').click()
    expect(find('#toast')).to_contain_text(words['refused'])
    check()

    # A program becomes a game, and gets its Focus settings back.
    page.keyboard.press('Control+3')
    row = lambda name: find('#focusList button', has_text=name).first
    find('#focusSearch').fill('Game7')
    row('Game7').click()
    expect(find('#focusOffer')).not_to_be_checked()
    find('#focusOffer').check()
    assert page.evaluate('window.options.games') == ['Game7.exe']
    check()
    find('#focusDuration').select_option('120')
    find('#focusLimit').uncheck()
    find('[data-action=startFocus]').click()
    find('[data-action=apply]').click()
    expect(find('[data-action=stopFocus]')).to_be_enabled()
    find('[data-action=stopFocus]').click()
    expect(find('[data-action=startFocus]')).to_be_enabled()
    find('#focusSearch').fill('')
    row('Discord').click()
    expect(find('#focusDuration')).to_have_value('60')
    expect(find('#focusLimit')).to_be_checked()
    find('#focusFilter button').nth(1).click()
    row('Game7').click()
    expect(find('#focusDuration')).to_have_value('120')
    expect(find('#focusLimit')).not_to_be_checked()
    row('Counter-Strike 2').click()
    expect(find('#focusOffer')).to_be_checked()
    find('#focusOffer').uncheck()
    assert page.evaluate('window.options.skip') == ['cs2.exe']
    find('#focusOffer').check()
    assert page.evaluate('window.options.skip') == []
    page.evaluate("window.newGame='Game7.exe';window.calls=[]")
    expect(find('#toast')).to_contain_text('Game7', timeout=12000)
    find('#toast [data-action=focusGame]').click()
    expect(find('#confirmTarget')).to_have_text('Game7.exe')
    expect(find('#focusDuration')).to_have_value('120')
    page.keyboard.press('Escape')

    # The causes of the worst moments.
    page.keyboard.press('Control+4')
    find('#historique [data-action=sessions]').click()
    check()
    find('[data-action=moments]').click()
    expect(find('.momentTable tbody tr')).to_have_count(8)
    expect(find('.momentTable')).to_contain_text(words['moments'])
    check()
    for w, h in SIZES:
        page.set_viewport_size(dict(width=w, height=h))
        wide = page.evaluate("(()=>{const t=document.querySelector('.momentTable');return [t.scrollWidth-t.clientWidth,t.getBoundingClientRect().right-t.closest('.dialogBody').getBoundingClientRect().right]})()")
        assert max(wide) <= 1, (lang, w, h, wide)
    find('[data-action=sessionBack]').click()
    expect(find('.sessionChart')).to_be_visible()
    page.keyboard.press('Escape')

    # Wi-Fi: weak signal, then no signal at all.
    page.keyboard.press('Control+2')
    find('#optimisation [data-action=tips]').click()
    find('#modal [data-action=wifi]').click()
    expect(find('#wifiLevel')).to_have_text(words['dim'])
    expect(find('#wifiChart svg')).to_be_visible(timeout=8000)
    check()
    page.evaluate("window.radio={state:'none',signal:0,band:'',mbps:0}")
    expect(find('#wifiLevel')).to_have_text(words['none'], timeout=8000)
    check()
    page.keyboard.press('Escape')

    # The report for the provider, as Windows would print it.
    page.evaluate(DAYS)
    page.evaluate('window.print=()=>{window.printed=true}')
    page.keyboard.press('Control+4')
    title = {'fr': 'Velox • Historique', 'en': 'Velox • History'}[lang]
    expect(page).to_have_title(title)
    find('#export').click()
    check()
    find('#plan-down').fill('500')
    for paper in ('A4', 'Letter'):
        find('[data-action=printDossier]').click()
        page.wait_for_function('window.printed')
        assert page.title().startswith(words['title']), page.title()
        expect(find('#dossier')).to_be_hidden()
        page.emulate_media(media='print')
        expect(find('#dossier h1')).to_have_text(words['report'])
        expect(find('#dossier')).to_contain_text(words['plan'])
        expect(find('#dossier')).to_contain_text(words['cut'])
        expect(find('main')).to_be_hidden()
        assert 'Counter' not in find('#dossier').inner_text()
        if lang == 'en':
            assert not page.evaluate(FRENCH), page.evaluate(FRENCH)
        # Printing for real also tells the page that it is over.
        sheet = page.pdf(format=paper, prefer_css_page_size=True)
        pages = len(re.findall(rb'/Type\s*/Page\b', sheet))
        assert pages == 1 and len(sheet) > 50000, (lang, paper, pages, len(sheet))
        page.emulate_media(media='screen')
        expect(find('#dossier')).to_have_count(0)
        expect(page).to_have_title(title)
        page.evaluate('window.printed=false')
        find('#export').click()
    page.keyboard.press('Escape')
    # The speeds of the plan are kept, and the table is still available.
    find('#export').click()
    expect(find('#plan-down')).to_have_value('500')
    page.evaluate('window.go.main.Desktop.SaveCSV=async text=>{window.table=text;return true}')
    find('[data-action=exportCSV]').click()
    page.wait_for_function("window.table?.split('\\r\\n').length===31")
    assert not errors, errors


def quiet(browser):
    """After a start with Windows, nothing is measured until the window opens."""
    page, errors = open_page(browser, script="""
        localStorage.setItem('velox.prefs', JSON.stringify({auto:true,live:true,limited:true,reduce:true}));
        window.hiddenStart=true;window.pings=0;
        const real=window.go.main.Desktop.Status,ping=window.go.main.Desktop.Ping;
        window.go.main.Desktop.Status=async()=>({...await real(),...(window.hiddenStart?{quiet:true}:{})});
        window.go.main.Desktop.Ping=async()=>{window.pings++;return ping()};
    """)
    page.wait_for_timeout(3500)
    assert page.evaluate('window.pings') == 0
    expect(page.locator('#toast')).to_be_hidden()
    page.evaluate("window.hiddenStart=false;window.on_wake('open')")
    page.wait_for_function('window.pings>3')
    expect(page.locator('#accueil')).to_be_visible()
    assert not errors, errors


def run(browser):
    page, errors = open_page(browser)
    find = page.locator
    check_sizes(page)
    find('#download').click()
    expect(find('#autoUpdates')).to_be_checked()
    find('#autoUpdates').uncheck()
    find('#checkUpdate').click()
    expect(find('#updateStatus')).to_have_text('Velox est à jour.')
    page.evaluate("window.proposedTag='v99.1.0'")
    find('#checkUpdate').click()
    expect(find('#getUpdate')).to_be_enabled()
    check_sizes(page)
    find('#getUpdate').click()
    check_sizes(page)
    assert page.evaluate('!window.requestedTag')
    find('#installUpdate').click()
    expect(find('#updateStatus')).to_contain_text('Installation bloquée')
    assert page.evaluate('window.requestedTag') == 'v99.1.0'
    page.keyboard.press('Escape')
    page.keyboard.press('Control+2')
    find('#detect').click()
    expect(find('#appList input:checked')).to_have_count(9)
    check_sizes(page)
    find('#optimisation .boostBtn').click()
    expect(find('#quickGame')).to_be_visible()
    check_sizes(page)
    page.keyboard.press('Escape')
    page.keyboard.press('Control+3')
    expect(find('#focusPager')).to_be_visible()
    check_sizes(page)
    find('#focusSearch').press('ArrowDown')
    page.keyboard.press('End')
    expect(find('#focusPager button').last).to_be_disabled()
    page.keyboard.press('Home')
    expect(find('#focusPager button').first).to_be_disabled()
    find('#focusPager button').last.click()
    expect(find('#focusPager button').first).to_be_enabled()
    find('#focusSearch').fill('VeryLongName')
    find('#focusSearch').press('Enter')
    expect(find('#focusPager')).to_be_hidden()
    find('[data-action=startFocus]').click()
    expect(find('#confirmTarget')).to_contain_text('VeryLongName')
    check_sizes(page)
    find('[data-action=apply]').click()
    expect(find('[data-action=stopFocus]')).to_be_enabled()
    find('#download').click()
    expect(find('#autoUpdates')).not_to_be_checked()
    find('#checkUpdate').click()
    find('#getUpdate').click()
    expect(find('#updateStatus')).to_contain_text('Terminez')
    page.keyboard.press('Escape')
    check_sizes(page)
    page.keyboard.press('Control+1')
    expect(find('#heroDesc')).to_contain_text('VeryLongName')
    check_sizes(page)
    page.keyboard.press('Control+3')
    focus_marking(page)
    features(page)
    page.keyboard.press('Control+4')
    expect(find('#records tbody tr')).to_have_count(100)
    check_sizes(page)
    assert not errors, errors


if __name__ == '__main__':
    part = sys.argv[1] if len(sys.argv) > 1 else 'run'
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=which('chromium'))
        {'run': run, 'guided': guided, 'background': background, 'english': english, 'extras': extras}[part](browser)
        browser.close()
        print('Desktop layout OK ·', part)
