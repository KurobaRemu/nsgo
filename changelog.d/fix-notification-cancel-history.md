### Fixed

- Stop retaining unbounded per-ID cancellation history in the in-memory notification scheduler when canceling never-scheduled IDs, showing immediate notifications, or completing one-shot deliveries (#4278, #4576 by @oneo-me).
