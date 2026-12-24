# Night Shift context investigation

The Dec 24 review found automatic compaction in four successful units followed by two failures. Both failed summaries consumed 6144 reasoning and 2048 output tokens under an 8192 generation limit. The retry ended with an additional idle success event without publication. The reported model capacity was 200704 with a configured 35% compaction buffer. A buffer estimate is not an exact trigger measurement.

The full governance read estimate was about 41,200 tokens by bytes divided by four. This is a size estimate, not measured prompt usage. In the retry two tool outputs each contained roughly 51 KB despite line limits. Prior sessions also completed with large prompts. Retrieval pressure and summary exhaustion are separate test questions. No claim that bounding line output alone solves both.

The branch starts from CP245 before the subsequent registration. Historical learning tasks are not correction inputs. For control and authorization see workflow/v3/state.md.
