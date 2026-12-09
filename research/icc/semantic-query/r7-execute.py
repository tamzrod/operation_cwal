#!/usr/bin/env python3
"""
R7.3 — Execute preregistered paired runs for representation effectiveness experiment.

Runs 6 formats × 3 repetitions = 18 total runs with fresh isolated contexts and independent scoring.
"""

import sys
import json
import random
from pathlib import Path
from datetime import datetime

# Add current directory to path
sys.path.insert(0, str(Path(__file__).parent))

from r7_runner import R7Runner, RunConfig


def create_semantic_content():
    """Create the fixed semantic content for all formats."""
    
    # Single ICC node with identical information across all formats
    semantic_data = {
        "node_id": "R7-TEST-NODE-001",
        "purpose": "Verify representation effectiveness across six R5 formats using identical semantic content",
        "constraints": [
            "Must use local inference only",
            "No external APIs or paid services",
            "Fresh isolated participant contexts required"
        ],
        "uncertainties": [
            "Token count availability depends on endpoint reporting",
            "Cache state not controlled between runs"
        ],
        "sources": [
            "R7 preregistration document",
            "R5 format specifications"
        ]
    }
    
    return semantic_data


def render_format(format_id: str, semantic_data: dict) -> str:
    """Render semantic content in specified format."""
    
    if format_id == "english_prose":
        return f"""This ICC node has the identifier {semantic_data['node_id']}. Its primary purpose is to {semantic_data['purpose']}. 

The following constraints apply: {'; '.join(semantic_data['constraints'])}.

There are some uncertainties present: {'; '.join(semantic_data['uncertainties'])}.

The sources for this information are: {'; '.join(semantic_data['sources'])}."""
    
    elif format_id == "structured_english":
        return f"""Node ID: {semantic_data['node_id']}
Purpose: {semantic_data['purpose']}
Constraints:
{chr(10).join('- ' + c for c in semantic_data['constraints'])}
Uncertainties:
{chr(10).join('- ' + u for u in semantic_data['uncertainties'])}
Sources:
{chr(10).join('- ' + s for s in semantic_data['sources'])}"""
    
    elif format_id == "markdown":
        return f"""# ICC Node: {semantic_data['node_id']}

## Purpose

{semantic_data['purpose']}

## Constraints

{chr(10).join('- ' + c for c in semantic_data['constraints'])}

## Uncertainties

{chr(10).join('- ' + u for u in semantic_data['uncertainties'])}

## Sources

{chr(10).join('- ' + s for s in semantic_data['sources'])}"""
    
    elif format_id == "json":
        return json.dumps(semantic_data, indent=2)
    
    elif format_id == "relationship_notation":
        return f"""NODE[{semantic_data['node_id']}]
  PURPOSE -> "{semantic_data['purpose']}"
  CONSTRAINTS -> [
{chr(10).join(f'    "{c}"' for c in semantic_data['constraints'])}
  ]
  UNCERTAINTIES -> [
{chr(10).join(f'    "{u}"' for u in semantic_data['uncertainties'])}
  ]
  SOURCES -> [
{chr(10).join(f'    "{s}"' for s in semantic_data['sources'])}
  ]"""
    
    elif format_id == "mixed":
        return f"""# ICC Node: {semantic_data['node_id']}

**Purpose:** {semantic_data['purpose']}

**Constraints:**
{chr(10).join(f'- {c}' for c in semantic_data['constraints'])}

**Uncertainties:**
```json
{json.dumps(semantic_data['uncertainties'], indent=2)}
```

**Sources:** {', '.join(semantic_data['sources'])}"""
    
    else:
        raise ValueError(f"Unknown format: {format_id}")


def main():
    """Execute the full R7.3 experiment."""
    
    print("R7.3 — Execute Preregistered Paired Runs")
    print("=" * 60)
    print()
    
    # Configuration from preregistration
    endpoint = "http://localhost:8765/v1"
    model = "Qwen4-35B-A3B-UD-IQ3_S-00001-of-00002.gguf"
    seed = 42
    
    # Create semantic content (held constant across all formats)
    semantic_data = create_semantic_content()
    semantic_content_id = "R7-FIXED-CONTENT-001"
    
    # Questions (identical across all formats)
    questions = [
        "What is the primary purpose of this node?",
        "List all constraints that apply.",
        "What uncertainties or unresolved items are present?",
        "What are the source references?"
    ]
    
    # Scoring key (hidden from participant)
    scoring_key_data = {
        "expected_purpose": semantic_data['purpose'],
        "expected_constraints": semantic_data['constraints'],
        "expected_uncertainties": semantic_data['uncertainties'],
        "expected_sources": semantic_data['sources']
    }
    
    # Formats under test (from R5)
    formats = [
        "english_prose",
        "structured_english",
        "markdown",
        "json",
        "relationship_notation",
        "mixed"
    ]
    
    # Randomize format order with recorded seed
    random.seed(seed)
    randomized_formats = formats.copy()
    random.shuffle(randomized_formats)
    
    print(f"Seed: {seed}")
    print(f"Randomized format order: {randomized_formats}")
    print(f"Endpoint: {endpoint}")
    print(f"Model: {model}")
    print()
    
    # Execute runs: 6 formats × 3 repetitions = 18 total
    all_results = []
    run_counter = 0
    
    for rep in range(1, 4):  # 3 repetitions
        print(f"\n{'='*60}")
        print(f"Repetition {rep}/3")
        print(f"{'='*60}")
        
        for format_id in randomized_formats:
            run_counter += 1
            run_id = f"R7-RUN-{run_counter:03d}"
            
            print(f"\n[{run_id}] Format: {format_id}")
            
            # Render content in specified format
            rendered_content = render_format(format_id, semantic_data)
            
            # Create runner with fresh config for each run
            config = RunConfig(
                format_id=format_id,
                semantic_content_id=semantic_content_id,
                seed=seed,
                endpoint=endpoint,
                model=model,
                temperature=0.0,
                max_tokens=2048
            )
            
            runner = R7Runner(config)
            
            # Execute run with role isolation
            try:
                result = runner.execute_run(
                    run_id=run_id,
                    rendered_content=rendered_content,
                    questions=questions,
                    scoring_key_data=scoring_key_data
                )
                
                all_results.append(result.to_dict())
                
                # Print summary
                status = "✓ ELIGIBLE" if result.eligible else f"✗ EXCLUDED ({result.exclusion_reason})"
                print(f"  Status: {status}")
                print(f"  Wall time: {result.wall_time_ms:.2f}ms")
                print(f"  Token count: {result.token_count if result.token_count else 'UNAVAILABLE'}")
                print(f"  Correctness: {result.correctness_score:.2f}")
                print(f"  Completeness: {result.completeness_score:.2f}")
                print(f"  Fidelity: {result.fidelity_score:.2f}")
                
            except Exception as e:
                print(f"  ✗ ERROR: {e}")
                import traceback
                traceback.print_exc()
    
    # Save results
    output_dir = Path(__file__).parent / ".local" / "R7-EXECUTION"
    output_dir.mkdir(parents=True, exist_ok=True)
    
    timestamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    output_file = output_dir / f"r7-results-{timestamp}.json"
    
    with open(output_file, 'w') as f:
        json.dump(all_results, f, indent=2)
    
    print(f"\n{'='*60}")
    print(f"Experiment complete")
    print(f"{'='*60}")
    print(f"Total runs: {len(all_results)}")
    print(f"Eligible runs: {sum(1 for r in all_results if r['eligible'])}")
    print(f"Excluded runs: {sum(1 for r in all_results if not r['eligible'])}")
    print(f"Results saved to: {output_file}")
    
    return 0


if __name__ == "__main__":
    sys.exit(main())
