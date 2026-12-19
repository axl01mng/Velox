"""Pictures of the README, from the built interface and invented data.

Run npm run build first, then: python tools/captures.py (Playwright for Python).
"""
import sys
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'tests'))
import layout  # noqa: E402

DEMO = """
localStorage.setItem('velox.prefs',JSON.stringify({auto:false,live:true,limited:false,keep:true,watch:true,reduce:true}));
(()=>{
    // A fixed sequence: two runs give the same pictures.
    let seed=7;
    const random=()=>(seed=seed*16807%2147483647)/2147483647,near=(v,by)=>v+(random()-.5)*2*by;
    const now=Date.now(),hour=3600000;
    const bridge=window.go.main.Desktop,programs=['chrome.exe','cs2.exe','Discord.exe','explorer.exe','msedge.exe','OneDrive.exe','obs64.exe','Spotify.exe','steam.exe'];
    localStorage.setItem('velox.history',JSON.stringify(Array.from({length:14},(_,i)=>{
        const bad=i%3===1;
        return {t:now-600000-i*9.3*hour,profile:0,active:!bad&&i%2===0,kind:'full',down:near(412,24),up:near(43,3),ping:near(17,1.5),jitter:near(1.8,.6),
            loadedDown:near(31,4),loadedUp:near(bad?118:34,6),brief:false,link:{kind:'wifi',mbps:866},box:{count:40,missed:0,idle:3,down:5,up:6},
            wifi:{state:'ok',signal:74,band:'5',mbps:866},source:'icmp'};
    })));
    const start=now-2.1*hour,minute=60000;
    const series=Array.from({length:120},(_,i)=>Math.round([22,23,71,72].includes(i)?near(150,50):near(24,4)+(random()>.95?22:0)));
    localStorage.setItem('velox.sessions',JSON.stringify([{id:start,end:start+96*minute,target:'cs2.exe',count:5760,lost:7,median:21,p95:33,max:204,spikes:34,
        worst:start+58*minute,outage:0,place:'line',cause:'up',series,losses:series.map((_,i)=>i===72?7:0),
        moments:[[18,164,18900,900,'up'],[19,128,17600,800,'up'],[41,74,150,600,'other'],[57,188,21300,700,'up'],[58,204,20800,900,'up'],[83,69,120,164000,'down']]
            .map(([at,ms,up,down,cause],i)=>({at:start+at*minute+i*7300,lasts:(i%3+1)*1000,ms,lost:i===4?3:0,up,down,cause}))}]));
    const first=Math.floor(now/hour)-24*7+1;
    const hours=Array.from({length:24*7},(_,i)=>{
        const at=new Date((first+i)*hour).getHours(),asleep=at<8,bad=at>=20&&at<23;
        return {h:first+i,n:asleep?0:58,median:bad?61:19,late:bad?16+i%5:i%11===0?5:0,lost:bad?3:0,home:0};
    }).filter(p=>p.n);
    // A line of 287 Mbit/s down and 43 up, shared by every transfer. No request leaves.
    const free={down:0,up:0},rate={down:287e3,up:43e3};
    window.fetch=(url,{body,signal})=>new Promise((done,fail)=>{
        const way=body?'up':'down',size=body?body.byteLength:+url.split('=')[1],at=performance.now();
        free[way]=Math.max(free[way],at)+size*8/rate[way];
        const timer=setTimeout(()=>done(new Response(body?'':new Uint8Array(size))),free[way]-at);
        signal.addEventListener('abort',()=>{clearTimeout(timer);fail(new DOMException('','AbortError'))});
    });
    Object.assign(bridge,{Apps:async()=>({names:programs}),Ping:async()=>{
        const busy=document.querySelector('#up.measuring')?16:document.querySelector('#down.measuring')?9:0;
        return {code:200,ms:Math.round(near(18+busy,2.4)+(random()>.94?9:0))};
    },Hours:async()=>hours,
        Wifi:async()=>({state:'ok',signal:74,band:'5',mbps:866})});
})();
"""


def captures(browser, lang):
    folder = ROOT / 'docs'
    folder.mkdir(exist_ok=True)
    context = browser.new_context(viewport=dict(width=1100, height=720), device_scale_factor=1.5, locale='fr-FR' if lang == 'fr' else 'en-GB')
    page, errors = layout.open_page(context, lang=lang, script=DEMO)
    find = page.locator

    def keep(name):
        page.mouse.move(0, 0)
        page.evaluate('document.activeElement?.blur()')
        page.wait_for_timeout(400)
        page.screenshot(path=folder / f'{name}-{lang}.png')

    find('#accueil .testBtn').click()
    expect(find('#toast')).to_be_visible(timeout=40000)
    find('#toast').evaluate('node=>node.hidden=true')
    page.wait_for_timeout(22000)
    keep('accueil')
    page.keyboard.press('Control+3')
    find('#focusList button', has_text='Counter-Strike 2').click()
    keep('focus')
    page.keyboard.press('Control+4')
    find('#historique [data-action=sessions]').click()
    keep('session')
    page.keyboard.press('Escape')
    find('#historique [data-action=hours]').click()
    expect(find('.hoursChart')).to_be_visible()
    keep('heures')
    assert not errors, errors
    context.close()


if __name__ == '__main__':
    with sync_playwright() as pw:
        chromium = pw.chromium.launch()
        for language in sys.argv[1:] or ('fr', 'en'):
            captures(chromium, language)
        chromium.close()
