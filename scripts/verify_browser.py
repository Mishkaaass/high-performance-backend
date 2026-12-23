"""Actual Chromium acceptance against the running full local stack, not mock data."""
import json
from pathlib import Path
import shutil
from playwright.sync_api import sync_playwright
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
        page.goto(URL,wait_until='networkidle')
        page.wait_for_function("document.querySelector('#backend').textContent.includes('PostgreSQL + Redis')")
        page.locator('#count').select_option('360');page.locator('#workers').select_option('8');page.locator('#run').click()
        page.wait_for_function("document.querySelector('#status').textContent.startsWith('Comparison complete')",timeout=120000)
        rows=page.locator('#results tr').all_inner_texts()
        assert len(rows)==3 and all('360 / 360' in row for row in rows),rows
        assert page.locator('#latency-chart progress').count()==3
        assert not errors,errors
        page.screenshot(path=str(OUT/'overview.png'),full_page=True)
        mobile=browser.new_page(viewport={'width':390,'height':844},device_scale_factor=1,is_mobile=True,has_touch=True)
        mobile.goto(URL,wait_until='networkidle')
        assert mobile.evaluate('document.documentElement.scrollWidth <= innerWidth'),'mobile horizontal overflow'
        mobile.screenshot(path=str(OUT/'mobile.png'),full_page=True)
        (OUT/'browser.json').write_text(json.dumps({'backend':'PostgreSQL + Redis','browser':browser.version,'rows':rows,'page_errors':errors,'mobile_width':390},indent=2)+'\n')
        browser.close()
    print('PASS: actual browser comparison, chart, correctness, mobile layout')
if __name__=='__main__':main()
