from pathlib import Path
import json, subprocess
def go(*args):
    return subprocess.check_output(['go',*args],cwd='engine',text=True).strip()
with open('THIRD_PARTY_NOTICES.md','w') as out:
    print('# Third-party notices\n\nResolved JavaScript inventory including tooling. Full dependency licenses accompany packages on install.\n',file=out)
    for path,package in json.load(open('package-lock.json'))['packages'].items():
        if not path: continue
        print('-',path.split('node_modules/')[-1],package.get('version'),package.get('license','see package'),file=out)
        if path[13:] in json.load(open('package.json'))['dependencies']:
            for f in Path(path).glob('LICENSE*'):
                if f.is_file(): print(f.read_text(errors='replace'),file=out)
    print('\n## Go toolchain and modules\n',file=out)
    print((Path(go('env','GOROOT'))/'LICENSE').read_text(),file=out)
    for spec in json.loads(go('mod','edit','-json'))['Require']:
        name=spec['Path']
        folder=Path(go('list','-m','-f','{{.Dir}}',name))
        print('\n###',name,spec['Version'],file=out)
        for f in folder.iterdir():
            if f.name.lower().startswith(('license','notice','copying')) and f.is_file(): print(f.read_text(errors='replace'),file=out)
