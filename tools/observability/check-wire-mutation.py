#!/usr/bin/env python3
"""Prove the real HTTP transition regression detects the previous composition.

This executes Go httptest code only, never a container or native fixture. The
committed source is untouched; the old composition exists only in a temporary
command-line package. Run after the normal corrected wire/race suite passes.
"""
import argparse,hashlib,json,os,subprocess,tempfile
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--output',type=Path);args=parser.parse_args()
    source=(ROOT/'tools/observability/load-fixture/main.go').read_text()
    begin=source.index('func fixtureMetricsHandler(');end=source.index('\ntype fixtureSampleCollector',begin)
    old='''func fixtureMetricsHandler(registry *metrics.Registry, count *atomic.Int64) http.Handler {
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
  registry.Handler().ServeHTTP(w,r)
  for i:=int64(0);i<count.Load();i++ {fmt.Fprintf(w,"astra_fixture_sample{slot=\\"%d\\"} 1\\n",i)}
 })
}
'''
    mutated=source[:begin]+old+source[end:]
    with tempfile.TemporaryDirectory(prefix='m014-wire-mutation-') as tmp:
        directory=Path(tmp);(directory/'main.go').write_text(mutated)
        (directory/'main_test.go').write_bytes((ROOT/'tools/observability/load-fixture/main_test.go').read_bytes())
        command=['go','test','-race','-count=1','-run','^TestMetricsWireTransitions$',str(directory/'main.go'),str(directory/'main_test.go')]
        result=subprocess.run(command,cwd=ROOT/'pkg',env=dict(os.environ,GOTOOLCHAIN='go1.25.8'),text=True,capture_output=True,timeout=180)
    output=result.stdout+result.stderr
    assert result.returncode==1 and 'FAIL: TestMetricsWireTransitions' in output and 'ErrorCategory:compression' in output,'Restored legacy composition did not fail the intended compression regression: '+output[-4000:]
    record=dict(status='PASS',scope='Go HTTP regression mutation only; no native/container acceptance',
        tested_commit=subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),
        original_source_sha256=hashlib.sha256(source.encode()).hexdigest(),mutated_source_sha256=hashlib.sha256(mutated.encode()).hexdigest(),
        restored_composition_exit=result.returncode,expected_failure='TestMetricsWireTransitions compression failure',output=output)
    if args.output:args.output.write_text(json.dumps(record,indent=2)+'\n')
    print(json.dumps(record))
if __name__=='__main__':main()
