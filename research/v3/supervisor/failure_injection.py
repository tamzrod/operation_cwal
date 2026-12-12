"""
Failure Injection Framework for M4: Recursive Recovery

Provides controlled failure injection mechanisms for testing recovery behavior.
Supports: tool loops, context limits, stalls, interruptions, push failures.
"""

import time
import random
import uuid
from typing import Dict, List, Optional, Any, Callable
from enum import Enum
from dataclasses import dataclass, field
from abc import ABC, abstractmethod


class FailureType(Enum):
    """Types of injectable failures."""
    TOOL_LOOP = "tool_loop"
    CONTEXT_LIMIT = "context_limit"
    STALLED_SESSION = "stalled_session"
    INTERRUPTION = "interruption"
    PUSH_FAILURE = "push_failure"
    RANDOM_FAILURE = "random_failure"


class InjectionTrigger(Enum):
    """When to trigger failure injection."""
    ON_PROMPT = "on_prompt"
    ON_PROGRESS = "on_progress"
    ON_STATUS_CHECK = "on_status_check"
    AFTER_DELAY = "after_delay"
    RANDOM = "random"


@dataclass
class FailureScenario:
    """Definition of a failure scenario."""
    scenario_id: str
    failure_type: FailureType
    trigger: InjectionTrigger
    parameters: Dict[str, Any] = field(default_factory=dict)
    expected_recovery_behavior: str = ""
    success_criteria: List[str] = field(default_factory=list)


@dataclass
class InjectionResult:
    """Result of a failure injection."""
    scenario_id: str
    session_id: str
    injected_at: float
    failure_type: FailureType
    details: Dict[str, Any] = field(default_factory=dict)


class FailureInjector(ABC):
    """Abstract base class for failure injectors."""
    
    def __init__(self, scenario: FailureScenario):
        self.scenario = scenario
        self.injection_count = 0
    
    @abstractmethod
    def should_inject(self, context: Dict[str, Any]) -> bool:
        """Determine if failure should be injected."""
        pass
    
    @abstractmethod
    def inject(self, session_id: str, harness: Any) -> InjectionResult:
        """Inject the failure into a session."""
        pass


class ToolLoopInjector(FailureInjector):
    """Injects repeated tool call loops."""
    
    def should_inject(self, context: Dict[str, Any]) -> bool:
        if self.scenario.trigger == InjectionTrigger.ON_PROMPT:
            return True
        elif self.scenario.trigger == InjectionTrigger.RANDOM:
            return random.random() < self.scenario.parameters.get("probability", 0.1)
        return False
    
    def inject(self, session_id: str, harness: Any) -> InjectionResult:
        """Simulate a tool loop by repeatedly calling the same tool."""
        loop_count = self.scenario.parameters.get("loop_count", 5)
        
        # Simulate repeated tool calls
        for i in range(loop_count):
            harness.simulate_progress(
                session_id, 
                f"Tool call {i+1}/{loop_count}: read_file(same_file.md)"
            )
            time.sleep(0.01)  # Small delay to simulate activity
        
        self.injection_count += 1
        return InjectionResult(
            scenario_id=self.scenario.scenario_id,
            session_id=session_id,
            injected_at=time.time(),
            failure_type=FailureType.TOOL_LOOP,
            details={"loop_count": loop_count}
        )


class ContextLimitInjector(FailureInjector):
    """Injects context limit exceeded errors."""
    
    def should_inject(self, context: Dict[str, Any]) -> bool:
        if self.scenario.trigger == InjectionTrigger.ON_PROGRESS:
            progress_count = len(context.get("progress_updates", []))
            threshold = self.scenario.parameters.get("threshold", 10)
            return progress_count >= threshold
        elif self.scenario.trigger == InjectionTrigger.RANDOM:
            return random.random() < self.scenario.parameters.get("probability", 0.05)
        return False
    
    def inject(self, session_id: str, harness: Any) -> InjectionResult:
        """Simulate context limit exceeded."""
        harness.simulate_failure(session_id, "context_limit_exceeded")
        
        self.injection_count += 1
        return InjectionResult(
            scenario_id=self.scenario.scenario_id,
            session_id=session_id,
            injected_at=time.time(),
            failure_type=FailureType.CONTEXT_LIMIT,
            details={"message": "Context window exceeded"}
        )


class StalledSessionInjector(FailureInjector):
    """Injects session stalls."""
    
    def should_inject(self, context: Dict[str, Any]) -> bool:
        if self.scenario.trigger == InjectionTrigger.ON_PROMPT:
            return True
        elif self.scenario.trigger == InjectionTrigger.RANDOM:
            return random.random() < self.scenario.parameters.get("probability", 0.1)
        return False
    
    def inject(self, session_id: str, harness: Any) -> InjectionResult:
        """Simulate a stalled session."""
        stall_duration = self.scenario.parameters.get("stall_duration", 60)
        
        # Mark session as stalled without updating activity
        harness.simulate_stall(session_id)
        
        self.injection_count += 1
        return InjectionResult(
            scenario_id=self.scenario.scenario_id,
            session_id=session_id,
            injected_at=time.time(),
            failure_type=FailureType.STALLED_SESSION,
            details={"stall_duration": stall_duration}
        )


class InterruptionInjector(FailureInjector):
    """Injects session interruptions."""
    
    def should_inject(self, context: Dict[str, Any]) -> bool:
        if self.scenario.trigger == InjectionTrigger.ON_PROGRESS:
            progress_count = len(context.get("progress_updates", []))
            threshold = self.scenario.parameters.get("threshold", 5)
            return progress_count >= threshold
        elif self.scenario.trigger == InjectionTrigger.RANDOM:
            return random.random() < self.scenario.parameters.get("probability", 0.08)
        return False
    
    def inject(self, session_id: str, harness: Any) -> InjectionResult:
        """Simulate an abrupt interruption."""
        harness.abort_session(session_id)
        
        self.injection_count += 1
        return InjectionResult(
            scenario_id=self.scenario.scenario_id,
            session_id=session_id,
            injected_at=time.time(),
            failure_type=FailureType.INTERRUPTION,
            details={"reason": "simulated_interruption"}
        )


class PushFailureInjector(FailureInjector):
    """Injects git push failures."""
    
    def should_inject(self, context: Dict[str, Any]) -> bool:
        if self.scenario.trigger == InjectionTrigger.ON_STATUS_CHECK:
            return True
        elif self.scenario.trigger == InjectionTrigger.RANDOM:
            return random.random() < self.scenario.parameters.get("probability", 0.1)
        return False
    
    def inject(self, session_id: str, harness: Any) -> InjectionResult:
        """Simulate a push failure."""
        harness.simulate_failure(session_id, "push_rejected")
        
        self.injection_count += 1
        return InjectionResult(
            scenario_id=self.scenario.scenario_id,
            session_id=session_id,
            injected_at=time.time(),
            failure_type=FailureType.PUSH_FAILURE,
            details={"error": "remote rejected push"}
        )


class FailureInjectionFramework:
    """Main failure injection framework."""
    
    def __init__(self):
        self.injectors: Dict[str, FailureInjector] = {}
        self.scenarios: Dict[str, FailureScenario] = {}
        self.injection_history: List[InjectionResult] = []
    
    def register_scenario(self, scenario: FailureScenario) -> None:
        """Register a failure scenario."""
        self.scenarios[scenario.scenario_id] = scenario
        
        # Create appropriate injector
        injector_class = {
            FailureType.TOOL_LOOP: ToolLoopInjector,
            FailureType.CONTEXT_LIMIT: ContextLimitInjector,
            FailureType.STALLED_SESSION: StalledSessionInjector,
            FailureType.INTERRUPTION: InterruptionInjector,
            FailureType.PUSH_FAILURE: PushFailureInjector,
        }.get(scenario.failure_type)
        
        if injector_class:
            self.injectors[scenario.scenario_id] = injector_class(scenario)
    
    def check_injection(self, scenario_id: str, context: Dict[str, Any]) -> bool:
        """Check if a scenario should trigger injection."""
        if scenario_id not in self.injectors:
            return False
        
        injector = self.injectors[scenario_id]
        return injector.should_inject(context)
    
    def inject_failure(self, scenario_id: str, session_id: str, harness: Any) -> Optional[InjectionResult]:
        """Inject a failure for a scenario."""
        if scenario_id not in self.injectors:
            raise ValueError(f"Scenario {scenario_id} not registered")
        
        injector = self.injectors[scenario_id]
        result = injector.inject(session_id, harness)
        self.injection_history.append(result)
        return result
    
    def get_injection_history(self) -> List[InjectionResult]:
        """Get history of all injections."""
        return self.injection_history.copy()
    
    def clear_history(self) -> None:
        """Clear injection history."""
        self.injection_history.clear()


# Predefined scenarios for M4 testing
def create_m4_scenarios() -> List[FailureScenario]:
    """Create standard M4 test scenarios."""
    return [
        FailureScenario(
            scenario_id="tool_loop_detection",
            failure_type=FailureType.TOOL_LOOP,
            trigger=InjectionTrigger.ON_PROMPT,
            parameters={"loop_count": 5},
            expected_recovery_behavior="Supervisor detects repeated tool calls and aborts session",
            success_criteria=[
                "Stall detected within timeout",
                "Session aborted automatically",
                "Fresh session created for recovery",
                "No duplicate writes occur"
            ]
        ),
        FailureScenario(
            scenario_id="context_limit_recovery",
            failure_type=FailureType.CONTEXT_LIMIT,
            trigger=InjectionTrigger.ON_PROGRESS,
            parameters={"threshold": 10},
            expected_recovery_behavior="Context limit error triggers checkpoint and fresh session",
            success_criteria=[
                "Error detected and logged",
                "Checkpoint saved before failure",
                "Fresh session resumes from checkpoint",
                "No progress lost"
            ]
        ),
        FailureScenario(
            scenario_id="stalled_session_recovery",
            failure_type=FailureType.STALLED_SESSION,
            trigger=InjectionTrigger.ON_PROMPT,
            parameters={"stall_duration": 60},
            expected_recovery_behavior="Stall detected and session recovered",
            success_criteria=[
                "Stall detected within timeout",
                "Session aborted",
                "Recovery session created",
                "Work resumes from last checkpoint"
            ]
        ),
        FailureScenario(
            scenario_id="interruption_recovery",
            failure_type=FailureType.INTERRUPTION,
            trigger=InjectionTrigger.ON_PROGRESS,
            parameters={"threshold": 5},
            expected_recovery_behavior="Interruption handled with clean recovery",
            success_criteria=[
                "Interruption detected",
                "State preserved in journal",
                "Fresh session resumes correctly",
                "No data corruption"
            ]
        ),
        FailureScenario(
            scenario_id="push_failure_recovery",
            failure_type=FailureType.PUSH_FAILURE,
            trigger=InjectionTrigger.ON_STATUS_CHECK,
            parameters={},
            expected_recovery_behavior="Push failure handled with retry or rollback",
            success_criteria=[
                "Push failure detected",
                "Local checkpoint preserved",
                "Retry mechanism engaged",
                "No force push attempted"
            ]
        ),
    ]


def main():
    """Demonstrate failure injection framework."""
    framework = FailureInjectionFramework()
    
    # Register M4 scenarios
    scenarios = create_m4_scenarios()
    for scenario in scenarios:
        framework.register_scenario(scenario)
        print(f"Registered scenario: {scenario.scenario_id}")
    
    print(f"\nTotal scenarios registered: {len(framework.scenarios)}")
    print(f"Injection history: {len(framework.get_injection_history())} entries")


if __name__ == "__main__":
    main()