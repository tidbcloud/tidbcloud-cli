# Readline lifecycle patch

Source: github.com/gohxs/readline, v0.0.0-20171011095936-a780388e6e7c.
The upstream MIT license is retained in LICENSE. Library source is copied unchanged
except for terminal.go: register the I/O goroutine in the WaitGroup before starting
it, rather than from inside the goroutine. This prevents Add/Wait races when a SQL
shell returns and closes its history before the terminal loop has started.

The same correction is documented in https://github.com/chzyer/readline/pull/152.
No sleeps, race-detector exclusions, or terminal behavior changes are introduced.
Remove this replacement when adopting an upstream version with the lifecycle fix.
