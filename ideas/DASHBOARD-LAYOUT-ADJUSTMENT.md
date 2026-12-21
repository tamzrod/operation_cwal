# Dashboard Layout Adjustment — Top Widgets Width Alignment

Status: NOTE — 2026-12-19. Prompt for editing the Operation CWAL Night Shift Grafana dashboard screenshot/layout.

## Goal

Resize the three top widgets (Prefill Tachometer, Decode Tachometer, and Context Tank) so their combined width exactly matches the width of the panel/box directly below them (the AI Telemetry section). Keep the original aspect ratio of each widget — do not stretch or distort the circular gauges or the Context Tank bar.

After resizing, shift the right-side cells/panels (Watchdog, Session Stream status indicators, Activity History) upward so they sit higher and the overall layout becomes tighter and more compact, with reduced empty space.

Maintain all original text, numbers, colors, styling, and Grafana branding exactly as they are.

## Prompt

```
Edit this dark-mode operations dashboard screenshot.

Resize the three top widgets (Prefill Tachometer, Decode Tachometer, and Context Tank) so their combined width exactly matches the width of the panel/box directly below them (the AI Telemetry section). Keep the original aspect ratio of each widget — do not stretch or distort the circular gauges or the Context Tank bar.

After resizing, shift the right-side cells/panels (Watchdog, Session Stream status indicators, Activity History) upward so they sit higher and the overall layout becomes tighter and more compact, with reduced empty space. Maintain all original text, numbers, colors, styling, and Grafana branding exactly as they are.

Result should look like a clean, professional dashboard layout adjustment with the three top widgets now spanning the same width as the box beneath them, aspect ratios preserved, and the right column shifted up.
```

## Notes

- Source image shows Operation CWAL Night Shift, session on `v3-preparation`, model bigmoe/bigmoe.
- Widgets are Grafana-powered gauges and tank.
- Related observability work is referenced in other idea notes (e.g. ICC Context Instrumentation).
