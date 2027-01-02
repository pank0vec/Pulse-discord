"""Generate the update manifest for the local build; never uploads files."""
from pathlib import Path
import hashlib, json, re
root=Path(__file__).resolve().parent
version=re.search(r'const releaseVersion\s*=\s*"([0-9.]+)"',(root/'Source/update.go').read_text(encoding='utf-8')).group(1)
files=['Pulse.exe','Extension/icon128.png','Extension/icon16.png','Extension/icon24.png','Extension/icon32.png','Extension/icon48.png','Extension/icon64.png','Extension/manifest.json','Extension/panel.html','Extension/panel.js','Extension/player.js','Extension/relay.js','Extension/theme.css','Extension/theme.js','Extension/worker.js']
assert json.loads((root/'Extension/manifest.json').read_text(encoding='utf-8'))['version']==version
assert (root/'Pulse.exe').read_bytes()[:2]==b'MZ'
out={'version':version,'files':{p:hashlib.sha256((root/p).read_bytes()).hexdigest() for p in files}}
(root/'pulse-update.json').write_text(json.dumps(out,indent=2)+'\n',encoding='utf-8')
(root/'SHA256SUMS.txt').write_text(out['files']['Pulse.exe']+'  Pulse.exe\n',encoding='utf-8')
print(f'Pulse {version}: {len(files)} SHA-256 checksums generated.')
