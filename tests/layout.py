"""Desktop layout regression test. Run after npm run build with Playwright for Python."""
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
const names=['OneDrive.exe', 'Discord.exe', 'VeryLongName'.repeat(18)+'.exe',
             ...Array.from({length:80}, (_,i)=>'Game'+i+'.exe')];
window.runtime={WindowSetTitle(){}};
window.go={main:{Desktop:{
    Status:async()=>state,
    CheckUpdate:async()=>window.proposedTag || '',
    InstallUpdate:async tag=>{window.requestedTag=tag;return 'signature'},
    Apps:async()=>({names}),
    Detect:async()=>({games:[2,6],apps:[0,1,2,3,4,5,6,7,8]}),
    Start:async config=>state={config,active:true,until:Date.now()+3600000},
    Stop:async()=>state={active:false,config:{}}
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


def run(browser):
    page = browser.new_page()
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    # Serve only the built resources. No network test or Windows action runs.
    def resource(route):
        path = urlparse(route.request.url)
        file = SITE / (Path(path.path).name or 'index.html')
        if path.hostname == 'velox.test' and file.is_file():
            route.fulfill(path=file)
        else:
            route.abort()

    page.route('**/*', resource)
    page.add_init_script(BRIDGE)
    page.goto('http://velox.test/')
    page.evaluate('document.fonts.ready')
    find = page.locator
    expect(find('#accueil')).to_be_visible()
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
    page.keyboard.press('Control+,')
    expect(find('#pref-auto')).to_be_visible()
    check_sizes(page)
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
    find('#accueil .boostBtn').click()
    page.keyboard.press('Control+4')
    expect(find('#records tbody tr')).to_have_count(100)
    check_sizes(page)
    assert not errors, errors


if __name__ == '__main__':
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=which('chromium'))
        run(browser)
        browser.close()
        print('Desktop layout OK')
