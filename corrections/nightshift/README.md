# Night Shift context investigation

The Dec 24 review found automatic compaction in four successful units followed by two failures. Both failed summaries consumed 6144 reasoning and 2048 output tokens under an 8192 generation limit. The retry ended with an additional idle success event without publication. The reported model capacity was 200704 with a configured 35% compaction buffer. A buffer estimate is not an exact trigger measurement.

The full governance read estimate was about 41,200 tokens by bytes divided by four. This is a size estimate, not measured prompt usage. In the retry two tool outputs each contained roughly 51 KB despite line limits. Prior sessions also completed with large prompts. Retrieval pressure and summary exhaustion are separate test questions. No claim that bounding line output alone solves both.

The branch starts from CP245 before the subsequent registration. Historical learning tasks are not correction inputs. For control and authorization see workflow/v3/state.md.

## C01 independent review, 24 December 2026

The isolated correction session finished without automatic compaction. Peak measured assistant input including cache was 51,895 tokens. A historical diff limited by lines still yielded roughly 51 KB of tool content, with input increasing from 11,293 to 24,276 on the next call. Supply the registration syntax directly and test bounding shell output as well as lookup results before integration.

The original checkpoint at dc907fa measured the payload before adding encoded_bytes. The actual CLI exceeded the 1,024-byte ceiling on control-character fixtures, reaching 1,044 bytes with 141 escaped 0x01 bytes. The review fix measures the final JSON including the size field and newline. On the same 63,041-byte synthetic fixture the full output is 535 bytes at offset 63,001. Reproduce with `cd corrections/nightshift && python3 -B -m unittest -v test_lookup`. Twelve tests passed, including the six new boundary cases. These are byte counts, not model token savings.

## Before returning to learning

Keep this branch's CURRENT, attempts and checkpoints isolated. Transfer only reviewed harness changes. Verify each step on disposable copies with a matched baseline before independent approval.

- Check tool output caps on large single lines, preserving complete evidence and precise pointers. Fail closed on ambiguity and drift.
- Exercise summary output exhaustion and compare fidelity and cost. Verify the effective reasoning configuration and the complete serialized output. Never infer success from an idle event after a failed summary.
- Reproduce a published registration with one unfinished checkpoint file. Check exact receipts, worktree bytes, ownership, settled inactivity, retry budget and independent remote verification. Require rejection of stale or missing evidence, duplicate registration and uncertain writes.
- For any approved live test, retain the existing attempt and counters. Require one writer, monitored normal invocation and verified remote checkpoint publication. Stop on discrepancies. No automatic rollout.
