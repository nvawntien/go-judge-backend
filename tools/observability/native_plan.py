"""Command construction shared by the runner and parser-contract preflight."""
from pathlib import Path
import argparse,runpy,sys
from unittest.mock import patch
ROOT=Path(__file__).resolve().parent

def stage_command(python,script,handoff,output,*args):
    command=[python,'-B',str(ROOT/script),'--output',str(output)]
    if script!='native-operator-denials.py':command+=['--handoff',str(handoff)]
    return [*command,*map(str,args)]

def validate_phase_parsers():
    """Exit at each real parser, before any fixture side effect is reachable."""
    class Parsed(Exception):pass
    contracts={
        'native-alloy-update.py':[], 'native-retirement-policy.py':[],
        'native-security.py':[], 'native-host-firewall.py':[], 'native-collector.py':[],
        'native-operator-setup.py':['--crds','fixture-crds','--kustomize','fixture-kustomize'],
        'native-operator-denials.py':['--public','fixture-public','--audit','fixture-audit'],
        'native-admitted.py':['--public','fixture-public','--audit','fixture-audit'],
        'native-shared-listener.py':['--public','fixture-public','--browser-done','fixture-done','--operator-audit','fixture-audit']}
    parse=argparse.ArgumentParser.parse_args
    def stop(parser,*args,**kwargs):parse(parser,*args,**kwargs);raise Parsed()
    for script,extra in contracts.items():
        command=stage_command(sys.executable,script,'fixture-handoff','fixture-output',*extra)
        with patch('sys.argv',command[2:]),patch.object(argparse.ArgumentParser,'parse_args',stop),patch.object(sys,'path',[str(ROOT),str(ROOT.parents[1]/'infra/azure/lifecycle'),*sys.path]):
            try:runpy.run_path(str(ROOT/script),run_name='__main__')
            except Parsed:pass
            else:raise AssertionError('Parser boundary not reached: '+script)
    return len(contracts)
