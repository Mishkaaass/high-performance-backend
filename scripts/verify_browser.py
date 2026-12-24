"""Actual Chromium acceptance against the running full local stack, not mock data."""
import json
from pathlib import Path
import re
import shutil
from playwright.sync_api import expect, sync_playwright
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'.lab'/'browser-evidence'
URL='http://127.0.0.1:18085/'

def main():
    OUT.mkdir(exist_ok=True)
    with sync_playwright() as p:
        chrome=shutil.which('google-chrome') or shutil.which('chromium')
        browser=p.chromium.launch(executable_path=chrome) if chrome else p.chromium.launch()
        page=browser.new_page(viewport={'width':1440,'height':1080},device_scale_factor=1)
        errors=[];page.on('pageerror',lambda err: errors.append(str(err)))
        response=page.goto(URL,wait_until='networkidle')
        assert response is not None and response.ok
        # Keep the application's strict CSP enabled. Locator assertions use
        # Playwright's injected selectors rather than a page-side string eval.
        csp=response.headers.get('content-security-policy','')
        assert "script-src 'self'" in csp and "'unsafe-eval'" not in csp, csp
        expect(page.locator('#backend')).to_contain_text('PostgreSQL + Redis',timeout=15000)
        page.locator('#count').select_option('360');page.locator('#workers').select_option('8');page.locator('#run').click()
        status=page.locator('#status')
        result_rows=page.locator('#results tr')
        try:
            expect(status).to_have_text(re.compile(r'^(Comparison complete|Experiment stopped or interrupted)'),timeout=120000)
            expect(status).to_have_text(re.compile(r'^Comparison complete'))
            expect(result_rows).to_have_count(3)
            expect(result_rows.locator('td:nth-child(1)')).to_have_text(['baseline','indexed','cached'])
            expect(result_rows.locator('td:nth-child(2)')).to_have_text(['360 / 360']*3)
            expect(result_rows.locator('td:nth-child(7)')).to_have_text(['0 / 0 / 0']*3)
            expect(page.locator('#latency-chart progress')).to_have_count(3)
            expect(page.locator('#run')).to_be_enabled()
            assert not errors,errors
        except Exception:
            print('Browser status:',status.inner_text(timeout=5000))
            print('Measured rows:',result_rows.all_inner_texts())
            print('Browser page errors:',errors)
            raise
        rows=result_rows.all_inner_texts()
        expect(page.locator('#window-results tr')).to_have_count(3)
        expect(page.locator('#window-results tr td:nth-child(8)')).to_have_text(['Consistent']*3)
        expect(page.locator('#experiment-summary')).to_contain_text('All measured responses were correct')
        page.screenshot(path=str(OUT/'overview.png'),full_page=True)
        page.locator('#trace-run').click()
        expect(page.locator('#trace-status')).to_contain_text('Inspection complete: 4 / 4 correct',timeout=20000)
        trace=page.locator('#trace-results tr')
        expect(trace).to_have_count(4)
        expect(trace.locator('td:nth-child(7)')).to_have_text(['Correct']*4)
        expect(trace.locator('td:nth-child(2)')).to_have_text(['sku-095000']*4)
        expect(trace.locator('td:nth-child(5)').last).to_have_text('cache-hit')
        page.screenshot(path=str(OUT/'quote-trace.png'),full_page=True)
        page.locator('#scenario').select_option('hot')
        expect(page.locator('#count')).to_have_value('120')
        page.locator('#run').click()
        expect(status).to_have_text(re.compile(r'^Comparison complete'),timeout=120000)
        expect(result_rows.locator('td:nth-child(2)')).to_have_text(['120 / 120']*3)
        hot=page.locator('#window-results tr').filter(has=page.get_by_text('cached',exact=True))
        expect(hot.locator('td:nth-child(3)')).to_have_text('0')
        expect(hot.locator('td:nth-child(4)')).to_have_text('120')
        expect(hot.locator('td:nth-child(8)')).to_have_text('Consistent')
        page.screenshot(path=str(OUT/'hot-key.png'),full_page=True)
        page.locator('#scenario').select_option('pressure')
        expect(page.locator('#workers')).to_have_value('32')
        page.locator('#count').select_option('120')
        page.locator('#run').click()
        expect(status).to_have_text(re.compile(r'^Comparison complete'),timeout=120000)
        expect(result_rows).to_have_count(3)
        for entry in result_rows.all():
            success,total=map(int,entry.locator('td:nth-child(2)').inner_text().split('/'))
            rate,busy,other=map(int,entry.locator('td:nth-child(7)').inner_text().split('/'))
            assert total==120 and success+rate+busy+other==total and other==0
        assert not errors,errors
        page.screenshot(path=str(OUT/'capacity.png'),full_page=True)
        mobile=browser.new_page(viewport={'width':390,'height':844},device_scale_factor=1,is_mobile=True,has_touch=True)
        mobile.goto(URL,wait_until='networkidle')
        dimensions=mobile.evaluate('() => ({scrollWidth: document.documentElement.scrollWidth, viewportWidth: window.innerWidth})')
        assert dimensions['scrollWidth'] <= dimensions['viewportWidth'],dimensions
        mobile.screenshot(path=str(OUT/'mobile.png'),full_page=True)
        (OUT/'browser.json').write_text(json.dumps({'backend':'PostgreSQL + Redis','browser':browser.version,'rows':rows,'page_errors':errors,'mobile_width':390},indent=2)+'\n')
        browser.close()
    print('PASS: actual browser comparison, chart, correctness, mobile layout')
if __name__=='__main__':main()
