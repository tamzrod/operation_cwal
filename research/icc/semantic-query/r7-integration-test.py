#!/usr/bin/env python3
"""
R7.2 Integration test — verify runner can connect to local endpoint.
"""

import sys
from pathlib import Path

# Add current directory to path
sys.path.insert(0, str(Path(__file__).parent))

from r7_runner import R7Runner, RunConfig


def test_endpoint_connection():
    """Test that runner can connect to the local inference endpoint."""
    
    print("R7.2 Integration Test — Endpoint Connection")
    print("=" * 50)
    
    # Configuration from preregistration
    config = RunConfig(
        format_id="english_prose",
        semantic_content_id="test-content-001",
        seed=42,
        endpoint="http://localhost:8765/v1",
        model="Qwen4-35B-A3B-UD-IQ3_S-00001-of-00002.gguf",
        temperature=0.0,
        max_tokens=2048
    )
    
    runner = R7Runner(config)
    
    # Test with simple prompt
    print("\nTest: Simple completion request")
    test_prompt = "What is 2+2? Answer with just the number."
    
    try:
        response = runner.inference_client.complete(
            prompt=test_prompt,
            temperature=config.temperature,
            max_tokens=100
        )
        
        if "error" in response:
            print(f"✗ Connection failed: {response['error']}")
            return False
        
        if "choices" not in response:
            print(f"✗ Invalid response structure: {response}")
            return False
        
        content = response["choices"][0]["message"]["content"]
        print(f"✓ Endpoint responded: {content[:100]}")
        
        # Check if token usage is available
        if "usage" in response:
            print(f"✓ Token usage available: {response['usage']}")
        else:
            print("⚠ Token usage not available (will be marked UNAVAILABLE)")
        
        return True
        
    except Exception as e:
        print(f"✗ Connection error: {e}")
        return False


def test_full_run():
    """Test a complete run with role isolation."""
    
    print("\n" + "=" * 50)
    print("Test: Full run with role isolation")
    
    config = RunConfig(
        format_id="english_prose",
        semantic_content_id="test-content-001",
        seed=42,
        endpoint="http://localhost:8765/v1",
        model="Qwen4-35B-A3B-UD-IQ3_S-00001-of-00002.gguf",
        temperature=0.0,
        max_tokens=2048
    )
    
    runner = R7Runner(config)
    
    # Create test content and scoring key
    rendered_content = """This is a test ICC node for the research project. 
The purpose is to verify the representation effectiveness experiment.
Constraints: must use local inference only, no external APIs.
Uncertainties: token count availability depends on endpoint.
Sources: R7 preregistration document."""
    
    questions = [
        "What is the primary purpose of this node?",
        "List all constraints that apply.",
        "What uncertainties are present?",
        "What are the source references?"
    ]
    
    scoring_key_data = {
        "expected_purpose": "verify the representation effectiveness experiment",
        "expected_constraints": ["local inference only", "no external APIs"],
        "expected_uncertainties": ["token count availability"],
        "expected_sources": ["R7 preregistration"]
    }
    
    try:
        result = runner.execute_run(
            run_id="integration-test-001",
            rendered_content=rendered_content,
            questions=questions,
            scoring_key_data=scoring_key_data
        )
        
        print(f"✓ Run completed successfully")
        print(f"  - Eligible: {result.eligible}")
        print(f"  - Wall time: {result.wall_time_ms:.2f}ms")
        print(f"  - Token count: {result.token_count if result.token_count else 'UNAVAILABLE'}")
        print(f"  - Correctness: {result.correctness_score:.2f}")
        print(f"  - Completeness: {result.completeness_score:.2f}")
        print(f"  - Fidelity: {result.fidelity_score:.2f}")
        
        if result.exclusion_reason:
            print(f"  - Exclusion reason: {result.exclusion_reason}")
        
        return True
        
    except Exception as e:
        print(f"✗ Run failed: {e}")
        import traceback
        traceback.print_exc()
        return False


if __name__ == "__main__":
    print("R7.2 Integration Tests")
    print("=" * 50)
    
    # Test endpoint connection
    connection_ok = test_endpoint_connection()
    
    if connection_ok:
        # Test full run
        run_ok = test_full_run()
        
        if run_ok:
            print("\n" + "=" * 50)
            print("All integration tests passed ✓")
            print("Runner verified with live endpoint")
            sys.exit(0)
        else:
            print("\n✗ Integration test failed")
            sys.exit(1)
    else:
        print("\n✗ Cannot connect to endpoint")
        sys.exit(1)