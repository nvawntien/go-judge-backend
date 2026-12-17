"""Validate every actual phase argv against its real argparse parser, before nodes."""
import argparse,runpy,sys,unittest
from pathlib import Path
from unittest.mock import patch
from native_plan import stage_command,ROOT
class Parsed(Exception):pass
class NativeCommands(unittest.TestCase):
    def test_every_phase_uses_its_actual_cli_contract(self):
        fixtures={
          'native-alloy-update.py':[], 'native-retirement-policy.py':[],
          'native-security.py':[], 'native-host-firewall.py':[], 'native-collector.py':[],
          'native-operator-setup.py':['--crds','fixture-crds','--kustomize','fixture-kustomize'],
          'native-operator-denials.py':['--public','fixture-public','--audit','fixture-audit'],
          'native-admitted.py':['--public','fixture-public','--audit','fixture-audit'],
          'native-shared-listener.py':['--public','fixture-public','--browser-done','fixture-done','--operator-audit','fixture-audit']}
        parse=argparse.ArgumentParser.parse_args
        def validate(parser,*args,**kwargs):
            parse(parser,*args,**kwargs)
            raise Parsed()
        for script,extra in fixtures.items():
            with self.subTest(script=script):
                command=stage_command(sys.executable,script,'fixture-handoff','fixture-output',*extra)
                with patch('sys.argv',command[2:]),patch.object(argparse.ArgumentParser,'parse_args',validate),patch.object(sys,'path',[str(ROOT),str(ROOT.parents[1]/'infra/azure/lifecycle'),*sys.path]):
                    with self.assertRaises(Parsed):runpy.run_path(str(ROOT/script),run_name='__main__')
