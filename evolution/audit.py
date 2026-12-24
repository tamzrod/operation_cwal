"""Run with PYTHONPATH pointing to the exported evolution/nightshift tree."""
import hashlib, unittest
import handoff as h, boundary as b, test_handoff as t, test_resume as r
class Audit(unittest.TestCase):
    def test_clean(self):
        self.assertTrue(h.decide(t.observation(),t.request())[0])
    def test_no_hold_override(self):
        bad=t.finished().replace("Execution: HOLD","Execution: ARMED_AUTONOMOUS")
        self.assertFalse(b.verify_completion(t.registered(),bad,t.UNIT,t.PARENT)[0])
        try:
            o=h.observe(t.registered(),bad,t.UNIT,t.PARENT,hold_verified=True,
                        local_tip=t.TIP,remote_tip=t.TIP,tests_ok=True,settled_idle=True,
                        observed_invocations=(t.OLD,),used_tokens=(t.OLD_TOKEN,),checkpoint=13)
        except (TypeError,ValueError):
            return
        self.assertFalse(h.decide(o,t.request())[0])
    def test_attempt_substitution(self):
        done=t.finished().replace('ATTEMPT-1','ATTEMPT-2')
        self.assertFalse(b.verify_completion(t.registered(),done,t.UNIT,t.PARENT)[0])
    def test_roadmap_substitution(self):
        done=t.finished().replace('ROAD-005','ROAD-999')
        self.assertFalse(b.verify_completion(t.registered(),done,t.UNIT,t.PARENT)[0])
    def test_attested_draft(self):
        x=r.EligibleFixture()
        self.addCleanup(x.doCleanups)
        x.setUp()
        obs=x.make_observation()
        self.assertEqual(x.verdict(obs)['decision'],'resume')
        obs['receipts'][0].update(name='state.md',sha256=hashlib.sha256((x.repo/'state.md').read_bytes()).hexdigest())
        x.draft.write_bytes(b'unverified replacement')
        self.assertEqual(x.verdict(obs)['decision'],'hold')
    def test_false_test_result(self):
        self.assertFalse(h.decide(t.observation(tests_ok='false'),t.request())[0])
    def test_false_state_only(self):
        self.assertFalse(h.decide(t.observation(),t.request(state_only='false'))[0])
    def test_broken_history(self):
        self.assertFalse(h.decide(t.observation(observed_invocations=None),t.request())[0])
    def test_foreign_remote_not_contacted(self):
        from unittest.mock import patch
        import resume
        x=r.EligibleFixture()
        self.addCleanup(x.doCleanups)
        x.setUp()
        with patch.object(resume, '_git', wraps=resume._git) as calls:
            try:
                x.verdict(trusted_remote=str(x.base/'different.git'))
            except resume.ResumeError:
                pass
        self.assertFalse(any(c.args[1]=='ls-remote' for c in calls.call_args_list))
if __name__=='__main__':unittest.main(verbosity=2)
