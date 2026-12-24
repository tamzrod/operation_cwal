import sys, unittest
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parent/'nightshift'))
from audit import Audit
units=['E17','E18','E19','E20','E21']
if len(sys.argv)!=2 or sys.argv[1] not in units: raise SystemExit(2)
names=['clean','no_hold_override','false_test_result','false_state_only','broken_history','attempt_substitution','roadmap_substitution','attested_draft','foreign_remote_not_contacted']
count=[5,7,9,9,9][units.index(sys.argv[1])]
suite=unittest.TestSuite(Audit('test_'+s) for s in names[:count])
raise SystemExit(not unittest.TextTestRunner().run(suite).wasSuccessful())
