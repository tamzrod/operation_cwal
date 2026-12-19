"""
Tests for Local Supervisor and Mock Harness
"""

import unittest
import tempfile
import shutil
from pathlib import Path
from supervisor import LocalSupervisor, SupervisorConfig, DurableJournal, EventType
from mock_harness import MockHarness, MockHarnessWithFailures


class TestDurableJournal(unittest.TestCase):
    """Test durable journal functionality."""
    
    def setUp(self):
        self.test_dir = tempfile.mkdtemp()
        self.journal = DurableJournal(Path(self.test_dir))
    
    def tearDown(self):
        shutil.rmtree(self.test_dir)
    
    def test_record_event(self):
        """Test recording an event."""
        entry = self.journal.record(
            EventType.SESSION_CREATED,
            session_id="test_session",
            task_id="TEST-001"
        )
        
        self.assertEqual(entry.event_type, EventType.SESSION_CREATED)
        self.assertEqual(entry.session_id, "test_session")
        self.assertEqual(entry.task_id, "TEST-001")
        self.assertEqual(entry.sequence, 0)
    
    def test_replay_events(self):
        """Test replaying events."""
        self.journal.record(EventType.SESSION_CREATED, session_id="s1")
        self.journal.record(EventType.SESSION_STARTED, session_id="s1")
        self.journal.record(EventType.SESSION_COMPLETED, session_id="s1")
        
        entries = self.journal.replay()
        
        self.assertEqual(len(entries), 3)
        self.assertEqual(entries[0].event_type, EventType.SESSION_CREATED)
        self.assertEqual(entries[1].event_type, EventType.SESSION_STARTED)
        self.assertEqual(entries[2].event_type, EventType.SESSION_COMPLETED)
    
    def test_get_session_history(self):
        """Test getting session history."""
        self.journal.record(EventType.SESSION_CREATED, session_id="s1")
        self.journal.record(EventType.SESSION_CREATED, session_id="s2")
        self.journal.record(EventType.SESSION_STARTED, session_id="s1")
        
        history = self.journal.get_session_history("s1")
        
        self.assertEqual(len(history), 2)
        self.assertTrue(all(e.session_id == "s1" for e in history))


class TestLocalSupervisor(unittest.TestCase):
    """Test local supervisor functionality."""
    
    def setUp(self):
        self.test_dir = tempfile.mkdtemp()
        self.config = SupervisorConfig(
            mode="mock",
            journal_directory=self.test_dir
        )
        self.supervisor = LocalSupervisor(self.config)
    
    def tearDown(self):
        shutil.rmtree(self.test_dir)
    
    def test_create_session(self):
        """Test session creation."""
        session_id = self.supervisor.create_session("TEST-001")
        
        self.assertIsNotNone(session_id)
        self.assertTrue(session_id.startswith("ses_"))
        self.assertEqual(self.supervisor.active_session_id, session_id)
        self.assertEqual(self.supervisor.current_task_id, "TEST-001")
    
    def test_issue_prompt(self):
        """Test prompt issuance."""
        session_id = self.supervisor.create_session("TEST-001")
        self.supervisor.issue_prompt(session_id)
        
        # Verify journal entry was created
        entries = self.supervisor.journal.replay()
        prompt_entries = [e for e in entries if e.event_type == EventType.SESSION_PROMPT_ISSUED]
        
        self.assertEqual(len(prompt_entries), 1)
        self.assertEqual(prompt_entries[0].session_id, session_id)
    
    def test_abort_session(self):
        """Test session abort."""
        session_id = self.supervisor.create_session("TEST-001")
        self.supervisor.abort_session(session_id, "test_reason")
        
        self.assertIsNone(self.supervisor.active_session_id)
        
        # Verify journal entry was created
        entries = self.supervisor.journal.replay()
        abort_entries = [e for e in entries if e.event_type == EventType.SESSION_ABORTED]
        
        self.assertEqual(len(abort_entries), 1)
        self.assertEqual(abort_entries[0].details.get("reason"), "test_reason")
    
    def test_record_checkpoint(self):
        """Test checkpoint recording."""
        self.supervisor.current_task_id = "TEST-001"
        self.supervisor.record_checkpoint(15)
        
        entries = self.supervisor.journal.replay()
        checkpoint_entries = [e for e in entries if e.event_type == EventType.CHECKPOINT_RECORDED]
        
        self.assertEqual(len(checkpoint_entries), 1)
        self.assertEqual(checkpoint_entries[0].details.get("checkpoint"), 15)


class TestMockHarness(unittest.TestCase):
    """Test mock harness functionality."""
    
    def setUp(self):
        self.harness = MockHarness()
    
    def test_create_session(self):
        """Test mock session creation."""
        session_id = self.harness.create_session({})
        
        self.assertIsNotNone(session_id)
        self.assertTrue(session_id.startswith("mock_ses_"))
        self.assertIn(session_id, self.harness.sessions)
    
    def test_issue_prompt(self):
        """Test prompt issuance."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "running")
        self.assertEqual(status["prompt_count"], 1)
    
    def test_simulate_progress(self):
        """Test progress simulation."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        self.harness.simulate_progress(session_id, "Task in progress")
        
        status = self.harness.get_status(session_id)
        self.assertIn("Task in progress", 
                     self.harness.sessions[session_id].progress_updates)
    
    def test_simulate_completion(self):
        """Test completion simulation."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        self.harness.simulate_completion(session_id)
        
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "completed")
    
    def test_simulate_stall(self):
        """Test stall simulation."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        self.harness.simulate_stall(session_id)
        
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "stalled")
    
    def test_simulate_failure(self):
        """Test failure simulation."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        self.harness.simulate_failure(session_id, "test_error")
        
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "failed")


class TestMockHarnessWithFailures(unittest.TestCase):
    """Test mock harness with failure injection."""
    
    def test_failure_injection(self):
        """Test that failures can be injected."""
        harness = MockHarnessWithFailures(failure_rate=1.0)  # Always fail
        harness.enable_failure_injection()
        
        session_id = harness.create_session({})
        harness.issue_prompt(session_id, "operation cwal")
        
        status = harness.get_status(session_id)
        self.assertEqual(status["status"], "failed")
    
    def test_stall_injection(self):
        """Test that stalls can be injected."""
        harness = MockHarnessWithFailures(stall_rate=1.0)  # Always stall
        harness.enable_stall_injection()
        
        session_id = harness.create_session({})
        harness.issue_prompt(session_id, "operation cwal")
        
        status = harness.get_status(session_id)
        self.assertEqual(status["status"], "stalled")


class TestIntegration(unittest.TestCase):
    """Integration tests for supervisor and mock harness."""
    
    def setUp(self):
        self.test_dir = tempfile.mkdtemp()
        self.config = SupervisorConfig(
            mode="mock",
            journal_directory=self.test_dir
        )
        self.supervisor = LocalSupervisor(self.config)
        self.harness = MockHarness()
    
    def tearDown(self):
        shutil.rmtree(self.test_dir)
    
    def test_full_session_lifecycle(self):
        """Test complete session lifecycle."""
        # Create session in harness (simulating OpenCode)
        harness_session_id = self.harness.create_session({})
        
        # Create corresponding session in supervisor
        session_id = self.supervisor.create_session("TEST-001")
        
        # Issue prompt
        self.supervisor.issue_prompt(session_id)
        self.harness.issue_prompt(harness_session_id, "operation cwal")
        
        # Simulate work
        self.harness.simulate_progress(harness_session_id, "Working on task")
        
        # Record checkpoint
        self.supervisor.record_checkpoint(1)
        
        # Complete session
        self.harness.simulate_completion(harness_session_id)
        
        # Verify journal entries
        entries = self.supervisor.journal.replay()
        
        self.assertTrue(any(e.event_type == EventType.SESSION_CREATED for e in entries))
        self.assertTrue(any(e.event_type == EventType.SESSION_PROMPT_ISSUED for e in entries))
        self.assertTrue(any(e.event_type == EventType.CHECKPOINT_RECORDED for e in entries))
    
    def test_recovery_scenario(self):
        """Test recovery from failure."""
        # Create and start session in harness
        harness_session_id = self.harness.create_session({})
        session_id = self.supervisor.create_session("TEST-001")
        self.supervisor.issue_prompt(session_id)
        self.harness.issue_prompt(harness_session_id, "operation cwal")
        
        # Simulate failure
        self.harness.simulate_failure(harness_session_id, "test_error")
        
        # Record recovery checkpoint
        self.supervisor.record_checkpoint(1)
        
        # Create new session for recovery
        recovery_harness_session_id = self.harness.create_session({})
        recovery_session_id = self.supervisor.create_session("TEST-001")
        self.supervisor.issue_prompt(recovery_session_id)
        self.harness.issue_prompt(recovery_harness_session_id, "operation cwal")
        
        # Verify both sessions in journal
        entries = self.supervisor.journal.replay()
        created_entries = [e for e in entries if e.event_type == EventType.SESSION_CREATED]
        
        self.assertEqual(len(created_entries), 2)


def run_tests():
    """Run all tests."""
    unittest.main(verbosity=2)


if __name__ == "__main__":
    run_tests()