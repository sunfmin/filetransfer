# File Transfer

A Claude-driven transfer tool. Claude invokes it to download resources; a standalone
window shows live progress. The download work outlives both the command line that
started it and the window that displays it.

## Language

**Transfer**:
One unit of work — one resource moved to a destination. Download-only for now; the
term is chosen so uploads fit the same concept later.
_Avoid_: task, job, download, item

**Engine**:
The single long-lived process that owns every Transfer and is the single source of
truth for their state. Both the Wrapper and the Progress window are thin clients of
it, reaching it over its RPC interface. It survives after the Wrapper exits and after
the Progress window closes.
_Avoid_: server, backend, service

**Wrapper**:
The thin command-line tool Claude invokes to start and query Transfers through the
Engine. This is the Skill's entry point — the command line is Claude-driven.
_Avoid_: agent, launcher

**Progress window**:
The standalone UI process that displays live Transfer progress (speed, size, time)
and issues controls, connecting to the Engine independently of the Wrapper. Closing
it never stops a Transfer.
_Avoid_: viewer, monitor, dashboard
