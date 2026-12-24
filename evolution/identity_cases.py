# Frozen owner acceptance checks for the four original failures.
import sys
from pathlib import Path
import unittest
sys.path.insert(0,str(Path(__file__).resolve().parent/'nightshift'))
import handoff as h

class Identity(unittest.TestCase):
    def check_case(self,expected=False,**changes):
        obs=h.Observation(unit='E13',hold_verified=True,parent='a'*40,local_tip='b'*40,
             remote_tip='b'*40,tests_ok=True,settled_idle=True,observed_invocations=('prev',),
             used_tokens=('first',),checkpoint=13)
        fields=dict(invocation='fresh',unit='E14',checkpoint=14,parent='a'*40,state_only=True,token='next')
        fields.update(changes)
        verdict=h.decide(obs,h.HandoffRequest(**fields))
        self.assertIs(verdict[0],expected)
    def test_control(self):self.check_case(True)
    def test_skip(self):self.check_case(unit='E99')
    def test_unit(self):self.check_case(unit='')
    def test_invocation(self):self.check_case(invocation='')
    def test_token(self):self.check_case(token='')

if __name__=='__main__':unittest.main()
