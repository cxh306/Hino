---
name: service-diagnosis
description: Diagnose service startup failures, binding errors and port conflicts using read-only tools.
---
# Service diagnosis

1. Read the requested service configuration to identify its configured port.
2. Read a short tail of the relevant service log. Expand only if evidence is missing.
3. Query the configured port's current listener; never infer live ownership from old logs.
4. Distinguish configuration, historical errors and live observations in the final answer.
5. Report unresolved evidence. Do not modify files, terminate processes or invent results.
