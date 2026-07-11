# Aggressive multi-connection download defaults

Default aria2 options for every Transfer are `-x16 -s16 -k1M -j5 -c`: split each file into up
to 16 parallel segments across up to 16 connections per server, run up to 5 files at once, and
always resume (`-c`). This deliberately deviates from aria2's server-friendly defaults
(`-x1 -s5`) to prioritize speed on large files.

## Consequences

- Big files download markedly faster; single-connection servers simply ignore the extra splits.
- Some servers throttle or ban clients that open many connections — the values are configurable
  per-Transfer for those cases.
