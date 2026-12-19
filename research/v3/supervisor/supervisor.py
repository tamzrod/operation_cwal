"""
Local Supervisor for Operation CWAL V3 Preparation

External single-worker controller with durable journal, session management,
lease and worktree isolation, stall detection, and recovery mechanisms.

Model/harness independent adapter layer.
"""

import json
import time
import uuid
from datetime import datetime, timezone
from enum import Enum
from pathlib import Path
from typing import Dict, List, Optional, Any
from dataclasses import dataclass, asdict


class EventType(Enum):
    """Journal event types."""
    SESSION_CREATED = "session_created"
    SESSION_STARTED = "session_started"
    SESSION_PROMPT_ISSUED = "session_prompt_issued"
    SESSION_STATUS_UPDATE = "session_status_update"
    SESSION_COMPLETED = "session_completed"
    SESSION_ABORTED = "session_aborted"
    SESSION_STALLED = "session_stalled"
    CHECKPOINT_RECORDED = "checkpoint_recorded"
    LEASE_ACQUIRED = "lease_acquired"
    LEASE_RELEASED = "lease_released"
    ERROR_OCCURRED = "error_occurred"


@dataclass
class JournalEntry:
    """Single journal entry."""
    timestamp: str
    event_type: EventType
    session_id: Optional[str]
    task_id: Optional[str]
    details: Dict[str, Any]
    sequence: int
    
    def to_dict(self) -> dict:
        """Convert to dictionary for JSON serialization."""
        data = asdict(self)
        data['event_type'] = self.event_type.value
        return data


class DurableJournal:
    """Persistent event journal with replay capability."""
    
    def __init__(self, journal_dir: Path):
        self.journal_dir = journal_dir
        self.journal_dir.mkdir(parents=True, exist_ok=True)
        self.sequence = 0
        self.current_journal_file = self._get_current_journal_file()
    
    def _get_current_journal_file(self) -> Path:
        """Get current journal file path (daily rotation)."""
        date_str = datetime.now(timezone.utc).strftime("%Y-%m-%d")
        return self.journal_dir / f"journal-{date_str}.jsonl"
    
    def record(self, event_type: EventType, session_id: Optional[str] = None,
               task_id: Optional[str] = None, **details) -> JournalEntry:
        """Record an event to the journal."""
        entry = JournalEntry(
            timestamp=datetime.now(timezone.utc).isoformat(),
            event_type=event_type,
            session_id=session_id,
            task_id=task_id,
            details=details,
            sequence=self.sequence
        )
        
        self.sequence += 1
        
        # Append to journal file
        with open(self.current_journal_file, 'a') as f:
            f.write(json.dumps(entry.to_dict()) + '\n')
        
        return entry
    
    def replay(self, since: Optional[str] = None) -> List[JournalEntry]:
        """Replay journal entries, optionally from a specific timestamp."""
        entries = []
        
        for journal_file in sorted(self.journal_dir.glob("journal-*.jsonl")):
            with open(journal_file, 'r') as f:
                for line in f:
                    if line.strip():
                        data = json.loads(line)
                        entry = JournalEntry(
                            timestamp=data['timestamp'],
                            event_type=EventType(data['event_type']),
                            session_id=data.get('session_id'),
                            task_id=data.get('task_id'),
                            details=data.get('details', {}),
                            sequence=data['sequence']
                        )
                        
                        if since is None or entry.timestamp >= since:
                            entries.append(entry)
        
        return sorted(entries, key=lambda e: e.sequence)
    
    def get_session_history(self, session_id: str) -> List[JournalEntry]:
        """Get all events for a specific session."""
        return [e for e in self.replay() if e.session_id == session_id]


@dataclass
class SupervisorConfig:
    """Supervisor configuration."""
    mode: str = "mock"  # "mock" or "opencode"
    max_session_duration_seconds: int = 3600
    stall_timeout_seconds: int = 300
    max_retries: int = 3
    
    session_prompt: str = "operation cwal"
    context_budget_tokens: int = 20000
    monitor_interval_seconds: int = 10
    
    worktree_base: str = "/tmp/opencode/worktrees"
    lease_timeout_seconds: int = 7200
    
    journal_directory: str = "research/v3/supervisor/journal"
    journal_rotation: str = "daily"
    journal_retention_days: int = 30
    
    checkpoint_verification: bool = True
    prevent_duplicate_writes: bool = True
    detect_lost_progress: bool = True


class LocalSupervisor:
    """Main supervisor controller."""
    
    def __init__(self, config: SupervisorConfig):
        self.config = config
        self.journal = DurableJournal(Path(config.journal_directory))
        self.active_session_id: Optional[str] = None
        self.current_task_id: Optional[str] = None
        self.session_start_time: Optional[float] = None
        
    def start(self) -> None:
        """Start the supervisor main loop."""
        self.journal.record(
            EventType.CHECKPOINT_RECORDED,
            task_id=self.current_task_id,
            message="Supervisor started",
            config_mode=self.config.mode
        )
        
        # Main loop would go here
        # For now, this is a placeholder for the architecture
        
    def create_session(self, task_id: str) -> str:
        """Create a new session for the given task."""
        session_id = f"ses_{uuid.uuid4().hex[:8]}"
        
        self.journal.record(
            EventType.SESSION_CREATED,
            session_id=session_id,
            task_id=task_id,
            mode=self.config.mode
        )
        
        self.active_session_id = session_id
        self.current_task_id = task_id
        self.session_start_time = time.time()
        
        return session_id
    
    def issue_prompt(self, session_id: str) -> None:
        """Issue the CWAL prompt to the session."""
        self.journal.record(
            EventType.SESSION_PROMPT_ISSUED,
            session_id=session_id,
            task_id=self.current_task_id,
            prompt=self.config.session_prompt
        )
    
    def monitor_session(self, session_id: str) -> Dict[str, Any]:
        """Monitor session status and health."""
        # Placeholder for monitoring logic
        return {
            "session_id": session_id,
            "status": "running",
            "elapsed_seconds": time.time() - self.session_start_time if self.session_start_time else 0
        }
    
    def abort_session(self, session_id: str, reason: str) -> None:
        """Abort a session safely."""
        self.journal.record(
            EventType.SESSION_ABORTED,
            session_id=session_id,
            task_id=self.current_task_id,
            reason=reason
        )
        
        self.active_session_id = None
        self.session_start_time = None
    
    def record_checkpoint(self, checkpoint_number: int) -> None:
        """Record a checkpoint event."""
        self.journal.record(
            EventType.CHECKPOINT_RECORDED,
            task_id=self.current_task_id,
            checkpoint=checkpoint_number
        )


def main():
    """Main entry point."""
    config = SupervisorConfig()
    supervisor = LocalSupervisor(config)
    
    print("Local Supervisor initialized")
    print(f"Mode: {config.mode}")
    print(f"Journal directory: {config.journal_directory}")
    
    # Example usage
    session_id = supervisor.create_session("V3-P001-M3")
    print(f"Created session: {session_id}")
    
    supervisor.issue_prompt(session_id)
    print(f"Issued prompt to session: {session_id}")
    
    status = supervisor.monitor_session(session_id)
    print(f"Session status: {status}")


if __name__ == "__main__":
    main()