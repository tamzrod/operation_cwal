"""
Mock Harness for Local Supervisor Testing

Simulates OpenCode sessions without requiring actual OpenCode instance.
Used for testing supervisor logic, stall detection, and recovery mechanisms.
"""

import time
import uuid
from typing import Dict, List, Optional, Any
from enum import Enum
from dataclasses import dataclass


class MockSessionStatus(Enum):
    """Mock session status."""
    CREATED = "created"
    RUNNING = "running"
    COMPLETED = "completed"
    ABORTED = "aborted"
    STALLED = "stalled"
    FAILED = "failed"


@dataclass
class MockSession:
    """Mock session state."""
    session_id: str
    status: MockSessionStatus
    created_at: float
    last_activity: float
    prompt_count: int = 0
    progress_updates: List[str] = None
    
    def __post_init__(self):
        if self.progress_updates is None:
            self.progress_updates = []


class MockHarness:
    """Mock OpenCode harness for testing supervisor logic."""
    
    def __init__(self):
        self.sessions: Dict[str, MockSession] = {}
        self.failure_injection_enabled = False
        self.stall_injection_enabled = False
    
    def create_session(self, config: Dict[str, Any]) -> str:
        """Create a mock session."""
        session_id = f"mock_ses_{uuid.uuid4().hex[:8]}"
        
        session = MockSession(
            session_id=session_id,
            status=MockSessionStatus.CREATED,
            created_at=time.time(),
            last_activity=time.time()
        )
        
        self.sessions[session_id] = session
        return session_id
    
    def issue_prompt(self, session_id: str, prompt: str) -> None:
        """Issue a prompt to a mock session."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        session.status = MockSessionStatus.RUNNING
        session.prompt_count += 1
        session.last_activity = time.time()
        session.progress_updates.append(f"Prompt issued: {prompt}")
    
    def get_status(self, session_id: str) -> Dict[str, Any]:
        """Get mock session status."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        return {
            "session_id": session.session_id,
            "status": session.status.value,
            "created_at": session.created_at,
            "last_activity": session.last_activity,
            "prompt_count": session.prompt_count,
            "elapsed_seconds": time.time() - session.created_at,
            "idle_seconds": time.time() - session.last_activity
        }
    
    def abort_session(self, session_id: str) -> None:
        """Abort a mock session."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        session.status = MockSessionStatus.ABORTED
        session.last_activity = time.time()
    
    def simulate_progress(self, session_id: str, update: str) -> None:
        """Simulate progress update."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        session.last_activity = time.time()
        session.progress_updates.append(update)
    
    def simulate_completion(self, session_id: str) -> None:
        """Simulate session completion."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        session.status = MockSessionStatus.COMPLETED
        session.last_activity = time.time()
    
    def simulate_stall(self, session_id: str) -> None:
        """Simulate session stall."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        session.status = MockSessionStatus.STALLED
        # Don't update last_activity to simulate stall
    
    def simulate_failure(self, session_id: str, error_type: str) -> None:
        """Simulate session failure."""
        if session_id not in self.sessions:
            raise ValueError(f"Session {session_id} not found")
        
        session = self.sessions[session_id]
        session.status = MockSessionStatus.FAILED
        session.last_activity = time.time()
        session.progress_updates.append(f"Failure: {error_type}")
    
    def enable_failure_injection(self) -> None:
        """Enable automatic failure injection."""
        self.failure_injection_enabled = True
    
    def disable_failure_injection(self) -> None:
        """Disable automatic failure injection."""
        self.failure_injection_enabled = False
    
    def enable_stall_injection(self) -> None:
        """Enable automatic stall injection."""
        self.stall_injection_enabled = True
    
    def disable_stall_injection(self) -> None:
        """Disable automatic stall injection."""
        self.stall_injection_enabled = False
    
    def get_all_sessions(self) -> List[Dict[str, Any]]:
        """Get all mock sessions."""
        return [self.get_status(sid) for sid in self.sessions.keys()]
    
    def cleanup_session(self, session_id: str) -> None:
        """Remove a session from tracking."""
        if session_id in self.sessions:
            del self.sessions[session_id]


class MockHarnessWithFailures(MockHarness):
    """Mock harness with configurable failure patterns."""
    
    def __init__(self, failure_rate: float = 0.1, stall_rate: float = 0.05):
        super().__init__()
        self.failure_rate = failure_rate
        self.stall_rate = stall_rate
    
    def issue_prompt(self, session_id: str, prompt: str) -> None:
        """Issue prompt with potential failure injection."""
        import random
        
        # Check for failure injection
        if self.failure_injection_enabled and random.random() < self.failure_rate:
            super().issue_prompt(session_id, prompt)
            self.simulate_failure(session_id, "random_failure")
            return
        
        # Check for stall injection
        if self.stall_injection_enabled and random.random() < self.stall_rate:
            super().issue_prompt(session_id, prompt)
            self.simulate_stall(session_id)
            return
        
        # Normal operation
        super().issue_prompt(session_id, prompt)


def main():
    """Main entry point for testing."""
    harness = MockHarness()
    
    print("Mock Harness initialized")
    
    # Create a session
    session_id = harness.create_session({})
    print(f"Created session: {session_id}")
    
    # Issue prompt
    harness.issue_prompt(session_id, "operation cwal")
    print(f"Issued prompt to session: {session_id}")
    
    # Check status
    status = harness.get_status(session_id)
    print(f"Session status: {status}")
    
    # Simulate progress
    harness.simulate_progress(session_id, "Task in progress")
    print("Simulated progress update")
    
    # Simulate completion
    harness.simulate_completion(session_id)
    print("Simulated session completion")
    
    # Final status
    final_status = harness.get_status(session_id)
    print(f"Final status: {final_status}")


if __name__ == "__main__":
    main()