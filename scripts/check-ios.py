from pathlib import Path
import plistlib,json
config=json.load(open('app.json'))['expo']['ios']
native=Path('ios/port21')
def read(name): return plistlib.loads((native/name).read_bytes())
info=read('Info.plist')
for key in ('NSFaceIDUsageDescription','NSLocalNetworkUsageDescription','UIFileSharingEnabled','LSSupportsOpeningDocumentsInPlace'):
    assert info[key]==config['infoPlist'][key], key
privacy=read('PrivacyInfo.xcprivacy')
assert not privacy['NSPrivacyTracking']
assert not privacy['NSPrivacyCollectedDataTypes']
assert all(row in privacy['NSPrivacyAccessedAPITypes'] for row in config['privacyManifests']['NSPrivacyAccessedAPITypes'])
assert read('port21.entitlements')=={}
assert 'app.port21.mobile' in Path('ios/port21.xcodeproj/project.pbxproj').read_text()
for f in Path('extensions/share').glob('*.*'):
    if f.suffix in ['.plist','.entitlements']: plistlib.loads(f.read_bytes())
print('Generated iOS configuration matches the base target.')
