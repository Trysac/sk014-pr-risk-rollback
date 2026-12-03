# Security & Threat Model

- **Defended:** The utility treats input as plain text. It enforces `MaxDiffBytes` (10 MiB) and `MaxDiffFiles` (5,000) to prevent memory exhaustion. 
- **Not Defended:** This utility does not execute the code within the diff, nor does it perform network lookups or environment variable reads. The analysis is strictly local, deterministic, and offline.
- **Limits:** Error messages truncate untrusted input fragments to 200 characters to prevent log injection.