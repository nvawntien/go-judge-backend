#!/usr/bin/env python3
"""Explicitly authorized synthetic build only; refuse existing image references."""
import argparse,hashlib,json,os,re,shutil,subprocess
from pathlib import Path
from native_archive import TAG,verify_archive
from native_inspection import inspect_resource,State
ROOT=Path(__file__).resolve().parents[2]


def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output',type=Path,required=True)
    parser.add_argument('--image-reference',default=TAG)
    args=parser.parse_args(argv);reference=args.image_reference
    assert reference==TAG or re.fullmatch(r'offline\.invalid/astracode/observability-load:m014-native-[a-f0-9]{12}',reference),'Scoped native reference required'
    def docker(*values,**kw):return subprocess.run(['docker','--context','default',*values],capture_output=True,text=True,timeout=15)
    previous=inspect_resource(docker,'image',reference)
    assert previous.state is State.ABSENT,'Pre-existing or UNKNOWN image reference: build refused without mutation'
    args.output.mkdir(parents=True,exist_ok=True)
    env=dict(os.environ,GOTOOLCHAIN='go1.25.8',CGO_ENABLED='0',GOOS='linux',GOARCH='amd64')
    assert 'go1.25.8' in subprocess.check_output(['go','version'],env=env,text=True)
    subprocess.run(['go','build','-o',str(args.output.resolve()/'load-fixture'),str(ROOT/'tools/observability/load-fixture/main.go')],cwd=ROOT/'pkg',env=env,check=True)
    shutil.copyfile(ROOT/'tools/observability/load-fixture/Dockerfile',args.output/'Dockerfile')
    (args.output/'.dockerignore').write_text('*\n!Dockerfile\n!load-fixture\n')
    subprocess.run(['docker','--context','default','build','--network','none','--pull=false','-t',reference,str(args.output)],check=True)
    archive=args.output/'load-fixture.tar'
    subprocess.run(['docker','--context','default','image','save','-o',str(archive),reference],check=True)
    verify_archive(archive,hashlib.sha256((args.output/'load-fixture').read_bytes()).hexdigest(),expected_tag=reference)
    from native_preflight import load_runtime
    result=load_runtime(archive,expected_tag=reference)
    result.update(source_sha256=hashlib.sha256((ROOT/'tools/observability/load-fixture/main.go').read_bytes()).hexdigest(),binary_sha256=hashlib.sha256((args.output/'load-fixture').read_bytes()).hexdigest(),build_environment={k:env[k] for k in ['GOTOOLCHAIN','CGO_ENABLED','GOOS','GOARCH']},image_reference=reference)
    (args.output/'load-identity.json').write_text(json.dumps(result,indent=2)+'\n')
    print(json.dumps(result));return 0


if __name__=='__main__':raise SystemExit(main())
