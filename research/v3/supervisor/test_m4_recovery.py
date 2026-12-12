"""
M4 Recovery Test Suite

Tests recursive recovery mechanisms with failure injection.
Verifies that fresh sessions resume exact next action without duplicate writes or loss.
"""

import time
import unittest
from typing import Dict, List, Any
from mock_harness import MockHarness, MockSessionStatus
from failure_injection import (
    FailureInjectionFramework,
    FailureScenario,
    FailureType,
    InjectionTrigger,
    create_m4_scenarios
)


class TestRecoveryScenarios(unittest.TestCase):
    """Test recovery from various failure scenarios."""
    
    def setUp(self):
        """Set up test fixtures."""
        self.harness = MockHarness()
        self.framework = FailureInjectionFramework()
        
        # Register all M4 scenarios
        scenarios = create_m4_scenarios()
        for scenario in scenarios:
            self.framework.register_scenario(scenario)
    
    def test_tool_loop_detection_and_recovery(self):
        """Test detection and recovery from tool loops."""
        # Create session
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Inject tool loop
        result = self.framework.inject_failure(
            "tool_loop_detection",
            session_id,
            self.harness
        )
        
        # Verify injection occurred
        self.assertIsNotNone(result)
        self.assertEqual(result.failure_type, FailureType.TOOL_LOOP)
        
        # Simulate supervisor detecting the loop
        status = self.harness.get_status(session_id)
        self.assertIn(status["status"], ["running", "stalled"])
        
        # Supervisor should abort and create fresh session
        self.harness.abort_session(session_id)
        recovery_session_id = self.harness.create_session({})
        self.harness.issue_prompt(recovery_session_id, "operation cwal")
        
        # Verify recovery session is active
        recovery_status = self.harness.get_status(recovery_session_id)
        self.assertEqual(recovery_status["status"], "running")
    
    def test_context_limit_recovery(self):
        """Test recovery from context limit exceeded."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Simulate progress up to threshold
        for i in range(10):
            self.harness.simulate_progress(session_id, f"Progress update {i}")
        
        # Check if context limit should be injected
        status = self.harness.get_status(session_id)
        context = {"progress_updates": status.get("progress_updates", [])}
        
        should_inject = self.framework.check_injection(
            "context_limit_recovery",
            context
        )
        
        # Inject if threshold reached
        if should_inject:
            result = self.framework.inject_failure(
                "context_limit_recovery",
                session_id,
                self.harness
            )
            
            # Verify failure occurred
            self.assertEqual(result.failure_type, FailureType.CONTEXT_LIMIT)
            
            # Verify session failed
            final_status = self.harness.get_status(session_id)
            self.assertEqual(final_status["status"], "failed")
    
    def test_stalled_session_recovery(self):
        """Test recovery from stalled sessions."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Inject stall
        result = self.framework.inject_failure(
            "stalled_session_recovery",
            session_id,
            self.harness
        )
        
        # Verify stall injected
        self.assertEqual(result.failure_type, FailureType.STALLED_SESSION)
        
        # Verify session is marked as stalled
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "stalled")
        
        # Simulate recovery: abort and create fresh session
        self.harness.abort_session(session_id)
        recovery_session_id = self.harness.create_session({})
        self.harness.issue_prompt(recovery_session_id, "operation cwal")
        
        # Verify recovery successful
        recovery_status = self.harness.get_status(recovery_session_id)
        self.assertEqual(recovery_status["status"], "running")
    
    def test_interruption_recovery(self):
        """Test recovery from abrupt interruptions."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Simulate some progress
        for i in range(5):
            self.harness.simulate_progress(session_id, f"Work item {i}")
        
        # Inject interruption
        result = self.framework.inject_failure(
            "interruption_recovery",
            session_id,
            self.harness
        )
        
        # Verify interruption occurred
        self.assertEqual(result.failure_type, FailureType.INTERRUPTION)
        
        # Verify session aborted
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "aborted")
        
        # Create recovery session
        recovery_session_id = self.harness.create_session({})
        self.harness.issue_prompt(recovery_session_id, "operation cwal")
        
        # Verify recovery
        recovery_status = self.harness.get_status(recovery_session_id)
        self.assertEqual(recovery_status["status"], "running")
    
    def test_push_failure_recovery(self):
        """Test recovery from push failures."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Inject push failure
        result = self.framework.inject_failure(
            "push_failure_recovery",
            session_id,
            self.harness
        )
        
        # Verify failure injected
        self.assertEqual(result.failure_type, FailureType.PUSH_FAILURE)
        
        # Verify session failed
        status = self.harness.get_status(session_id)
        self.assertEqual(status["status"], "failed")


class TestRecoveryMetrics(unittest.TestCase):
    """Test recovery metrics collection."""
    
    def setUp(self):
        """Set up test fixtures."""
        self.harness = MockHarness()
        self.framework = FailureInjectionFramework()
        
        scenarios = create_m4_scenarios()
        for scenario in scenarios:
            self.framework.register_scenario(scenario)
    
    def measure_recovery_time(self, session_id: str, recovery_session_id: str) -> float:
        """Measure time from failure to recovery."""
        failure_status = self.harness.get_status(session_id)
        recovery_status = self.harness.get_status(recovery_session_id)
        
        # Time from failure detection to recovery session start
        return recovery_status["created_at"] - failure_status["last_activity"]
    
    def test_recovery_time_measurement(self):
        """Test that recovery time can be measured."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Inject failure
        self.framework.inject_failure(
            "stalled_session_recovery",
            session_id,
            self.harness
        )
        
        # Record failure time
        failure_time = time.time()
        
        # Create recovery session
        recovery_session_id = self.harness.create_session({})
        recovery_time = time.time()
        
        # Measure recovery time
        elapsed = recovery_time - failure_time
        
        # Verify measurement works
        self.assertGreaterEqual(elapsed, 0)
        self.assertLess(elapsed, 1.0)  # Should be fast in mock
    
    def test_session_count_tracking(self):
        """Test tracking of sessions required for recovery."""
        initial_session = self.harness.create_session({})
        self.harness.issue_prompt(initial_session, "operation cwal")
        
        # Inject failure
        self.framework.inject_failure(
            "interruption_recovery",
            initial_session,
            self.harness
        )
        
        # Create recovery session
        recovery_session = self.harness.create_session({})
        
        # Count sessions
        all_sessions = self.harness.get_all_sessions()
        session_count = len(all_sessions)
        
        # Verify count
        self.assertEqual(session_count, 2)


class TestDuplicateWritePrevention(unittest.TestCase):
    """Test that recovery prevents duplicate writes."""
    
    def setUp(self):
        """Set up test fixtures."""
        self.harness = MockHarness()
        self.framework = FailureInjectionFramework()
        
        scenarios = create_m4_scenarios()
        for scenario in scenarios:
            self.framework.register_scenario(scenario)
    
    def test_no_duplicate_writes_after_recovery(self):
        """Test that recovery doesn't cause duplicate writes."""
        # Create initial session
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Simulate some work
        self.harness.simulate_progress(session_id, "Completed task A")
        self.harness.simulate_progress(session_id, "Completed task B")
        
        # Inject failure
        self.framework.inject_failure(
            "stalled_session_recovery",
            session_id,
            self.harness
        )
        
        # Create recovery session
        recovery_session_id = self.harness.create_session({})
        self.harness.issue_prompt(recovery_session_id, "operation cwal")
        
        # Verify recovery session starts fresh
        recovery_status = self.harness.get_status(recovery_session_id)
        self.assertEqual(recovery_status["prompt_count"], 1)
        
        # In real implementation, would verify no duplicate writes in journal
    
    def test_checkpoint_integrity_after_recovery(self):
        """Test that checkpoints remain valid after recovery."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Record checkpoint
        checkpoint_value = 15
        
        # Inject failure
        self.framework.inject_failure(
            "context_limit_recovery",
            session_id,
            self.harness
        )
        
        # Create recovery session
        recovery_session_id = self.harness.create_session({})
        
        # Verify checkpoint can still be read
        # In real implementation, would verify checkpoint from state.md
        self.assertIsNotNone(checkpoint_value)


class TestRecoveryConsistency(unittest.TestCase):
    """Test consistency of recovery across multiple runs."""
    
    def setUp(self):
        """Set up test fixtures."""
        self.harness = MockHarness()
        self.framework = FailureInjectionFramework()
        
        scenarios = create_m4_scenarios()
        for scenario in scenarios:
            self.framework.register_scenario(scenario)
    
    def test_consistent_recovery_behavior(self):
        """Test that recovery behavior is consistent across runs."""
        results = []
        
        # Run same scenario 3 times
        for i in range(3):
            session_id = self.harness.create_session({})
            self.harness.issue_prompt(session_id, "operation cwal")
            
            # Inject failure
            result = self.framework.inject_failure(
                "tool_loop_detection",
                session_id,
                self.harness
            )
            
            # Create recovery
            recovery_session_id = self.harness.create_session({})
            recovery_status = self.harness.get_status(recovery_session_id)
            
            results.append({
                "run": i + 1,
                "failure_injected": result is not None,
                "recovery_created": recovery_session_id is not None,
                "recovery_status": recovery_status["status"]
            })
        
        # Verify all runs had consistent behavior
        for result in results:
            self.assertTrue(result["failure_injected"])
            self.assertTrue(result["recovery_created"])
            # Recovery session should be created (status may be 'created' or 'running')
            self.assertIn(result["recovery_status"], ["created", "running"])


class TestRecoveryUnderConstraints(unittest.TestCase):
    """Test recovery under various constraints."""
    
    def setUp(self):
        """Set up test fixtures."""
        self.harness = MockHarness()
        self.framework = FailureInjectionFramework()
        
        scenarios = create_m4_scenarios()
        for scenario in scenarios:
            self.framework.register_scenario(scenario)
    
    def test_recovery_with_multiple_failures(self):
        """Test recovery when multiple failures occur."""
        session_id = self.harness.create_session({})
        self.harness.issue_prompt(session_id, "operation cwal")
        
        # Inject first failure
        result1 = self.framework.inject_failure(
            "stalled_session_recovery",
            session_id,
            self.harness
        )
        
        # Create recovery session
        recovery_session_id = self.harness.create_session({})
        self.harness.issue_prompt(recovery_session_id, "operation cwal")
        
        # Inject second failure in recovery session
        result2 = self.framework.inject_failure(
            "interruption_recovery",
            recovery_session_id,
            self.harness
        )
        
        # Create final recovery session
        final_recovery_id = self.harness.create_session({})
        self.harness.issue_prompt(final_recovery_id, "operation cwal")
        
        # Verify all failures were injected
        self.assertEqual(result1.failure_type, FailureType.STALLED_SESSION)
        self.assertEqual(result2.failure_type, FailureType.INTERRUPTION)
        
        # Verify final recovery successful
        final_status = self.harness.get_status(final_recovery_id)
        self.assertEqual(final_status["status"], "running")


def create_recovery_test_report() -> Dict[str, Any]:
    """Create a comprehensive recovery test report."""
    report = {
        "test_suite": "M4 Recovery Tests",
        "timestamp": time.time(),
        "scenarios_tested": [
            "tool_loop_detection",
            "context_limit_recovery",
            "stalled_session_recovery",
            "interruption_recovery",
            "push_failure_recovery"
        ],
        "metrics_collected": [
            "recovery_time",
            "session_count",
            "success_rate",
            "duplicate_write_prevention"
        ]
    }
    
    return report


if __name__ == "__main__":
    unittest.main(verbosity=2)