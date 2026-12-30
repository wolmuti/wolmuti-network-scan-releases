#!/usr/bin/env python3
"""Draws assets/icon.{png,ico,icns} from web/icon.svg. Needs Pillow and node with Playwright."""
import io, os, subprocess, sys
from PIL import Image
os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..'))
js = """const {chromium}=require('playwright'),fs=require('fs');(async()=>{const b=await chromium.launch();
const p=await b.newPage({viewport:{width:1024,height:1024}});const s='data:image/svg+xml;base64,'+fs.readFileSync('web/icon.svg').toString('base64');
await p.setContent('<style>*{margin:0}img{width:1024px;height:1024px;display:block}</style><img src="'+s+'">');
process.stdout.write(await p.screenshot({omitBackground:true}));await b.close();})();"""
im = Image.open(io.BytesIO(subprocess.run(['node', '-e', js], stdout=subprocess.PIPE, check=True).stdout)).convert('RGBA')
im.resize((512, 512), Image.LANCZOS).save('assets/icon.png', optimize=True)
im.save('assets/icon.ico', sizes=[(n, n) for n in (16, 24, 32, 48, 64, 128, 256)])
im.save('assets/icon.icns')
