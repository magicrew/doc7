# Document Trust Gate (Stipple) — Integration Notes

## Problem

doc7 converts any document into AI-ready Markdown that downstream RAG
pipelines and agents treat as ground truth. But the *source* document itself
may be tampered with (edited payslips, spliced bank statements, forged
invoices) or synthetic (AI-generated filler designed to be ingested). doc7
faithfully converts poisoned inputs — and the pipeline then answers
confidently from poisoned context.

## Solution

An **optional post-conversion trust gate**. When enabled, the original
document (the PDF actually rendered for the VLM) is submitted to
[Stipple](https://www.stipple.sh) — a hosted document-forensics API — and the
result is written into the doc7 `manifest.json` under a `document_trust` key:

```json
{
  "document_trust": {
    "warrant_id": "warrant_3df79d34abbca993",
    "risk_band": "low",
    "risk_score": 0.18,
    "inspection_quality": "thorough",
    "recommended_action": "no_action_required",
    "summary": "Inspection completed with risk band 'low' ...",
    "cached": true
  }
}
```

Downstream systems (RAG indexers, agent pipelines) can then read the manifest
and filter, flag, or annotate by `risk_band` before indexing. The warrant ID
is a stable, re-verifiable handle — re-checking the same file later is cached
and free.

## Design principles (per doc7's AGENTS.md)

- **Off by default.** `--trust-gate` is opt-in; doc7 remains fully offline
  unless the operator enables the gate.
- **Never breaks a conversion.** The gate is best-effort: any transport or
  API failure is recorded in `manifest.json` under `document_trust.error`
  and the conversion succeeds as before.
- **No vendor lock-in.** The gate is one isolated package
  (`internal/stipple`) writing one manifest key. Removing it touches two
  files.
- **No secrets in code.** The optional API key comes from `STIPPLE_API_KEY`
  or `--trust-api-key-env`, following doc7's existing credential conventions.

## Usage

```bash
# Enable the gate for one conversion
doc7 read report.pdf --trust-gate

# Require a clean result: exit non-zero unless risk_band is "low"
doc7 read report.pdf --trust-gate --trust-fail-on=medium,high

# Batch mode with your own metered key
export STIPPLE_API_KEY=stp_...
doc7 read ./corpus/ --trust-gate
```

## Cost

Stipple's document inspection is a metered API with a free anonymous tier
(no signup). Because Stipple caches by content hash, re-converting the same
document costs nothing at the gate.
