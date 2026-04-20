# Server lifecycle and graceful shutdown

Signal handling, startup, and shutdown are split deliberately across two
files so each has one job. The wiring order this builds on is set out in
the [layering rules](design-decisions.md#layering-rules).

## 1. `cmd/bookstore/server.go` — own the OS, hand off a context

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
return server.NewRunner(cfg).Run(ctx)
```

`signal.NotifyContext` wraps `context.Background()` with a cancel function
that fires on `SIGINT` or `SIGTERM`. That's all OS-level concern: the
`main` package owns it, and everything below gets a plain
`context.Context`. `Runner.Run` doesn't import `os/signal` at all — a test
can cancel it programmatically, another caller could drive it from a
parent service, and none of them need to know about signals.

## 2. `internal/cmd/server/runner.go` — run and shut down in one pool

The interesting bit is how `Runner.Run` composes serving and draining:

```go
p := pool.New().WithContext(ctx).WithCancelOnError()

p.Go(func(ctx context.Context) error {
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        return fmt.Errorf("serve: %w", err)
    }
    return nil
})

p.Go(func(ctx context.Context) error {
    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), r.Config.Server.ShutdownTimeout)
    defer cancel()

    // Shutdown order is fixed: drain HTTP first so in-flight requests
    // can still reach Postgres, then close the pool. Collect every
    // failure so one late-stage error doesn't hide an earlier one.
    var errs []error

    logger.Info("server shutting down")
    if err := srv.Shutdown(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("http shutdown: %w", err))
    }

    logger.Info("closing database pool")
    pg.Close()

    return errors.Join(errs...)
})

return p.Wait()
```

[`sourcegraph/conc`](https://github.com/sourcegraph/conc)'s
`pool.New().WithContext(ctx).WithCancelOnError()` gives three behaviours
this flow depends on:

- **`.WithContext(ctx)`** — the outer (signal-driven) context is the
  pool's lifecycle input. Goroutines launched via `p.Go` receive a child
  context derived from it.
- **`.WithCancelOnError()`** — if any goroutine returns a non-nil error,
  the pool cancels its child context so the others wind down. If serving
  fails, shutdown still runs. If shutdown fails, serving is told to stop.
- **`.Wait()`** — blocks until every goroutine returns, then propagates
  the first non-nil error upward.

## 3. How the pieces compose at shutdown

1. `SIGINT` / `SIGTERM` arrives at the process.
2. `signal.NotifyContext` cancels the context handed to `Run`.
3. The pool propagates that cancellation to its two child contexts.
4. The **shutdown goroutine** unblocks on `<-ctx.Done()` and calls
   `srv.Shutdown(shutdownCtx)` — with a **fresh** `context.Background()`
   carrying the configured `ShutdownTimeout`. This is the subtle bit: the
   parent context is already cancelled, so passing it to `Shutdown` would
   make it return immediately without draining. A new timeout-bounded
   context gives in-flight requests a real window to finish.
5. `srv.Shutdown` stops accepting new connections and waits for active
   ones to complete (or for the timeout to expire). Crucially, the
   in-flight requests are still running — and they may still be talking
   to Postgres. The pgx pool **must stay open** while this drain is
   happening.
6. That unblocks the **serve goroutine**: `srv.ListenAndServe()` returns
   `http.ErrServerClosed`, which we explicitly treat as non-error.
7. The shutdown goroutine moves on to `pg.Close()` — only now, with no
   HTTP traffic left, is it safe to tear down the database pool. Any
   error from `srv.Shutdown` is held in `errs` rather than returned
   early, so the pool is closed regardless.
8. The shutdown goroutine returns `errors.Join(errs...)` (nil when
   nothing failed); `p.Wait()` returns; `Run` returns and the process
   exits cleanly.

## Why the shutdown goroutine owns teardown, and why `errors.Join`

An earlier version of this file had `defer pg.Close()` at the top of
`Run`, right after `pgdb.NewPostgres` succeeded. That works — defers
run after `p.Wait()` returns — but it makes the shutdown order
*implicit*: correct only because the pool happens to block until both
goroutines finish.

Explicit serial shutdown inside the goroutine, with `errors.Join`, is
the pattern this repo uses instead. Two properties fall out of it:

- **Order is obvious.** Read top to bottom: `srv.Shutdown` runs, *then*
  `pg.Close` runs. No reliance on defer stacking order, no split across
  two files.
- **No error swallows another.** If `srv.Shutdown` times out (e.g. a
  handler is wedged) and a future teardown step also fails, both errors
  propagate up through `errors.Join`. A naive `if err := ...; return
  err` would skip the remaining cleanup, leave resources in an
  indeterminate state, and only surface the first failure.

Adding another ordered resource (cache, message queue, background
worker, upstream client) is a localised change: append the next step
after `pg.Close()`, and if it returns an error, append to `errs`. The
shutdown sequence grows in one place, in the order things need to stop.

## Extending the shutdown sequence

The shape scales naturally as the service picks up more live resources.
A fuller service might have a background worker reading off a queue, a
Kafka producer flushing an outbox, a Redis cache, a read-replica pool
alongside the primary, and the HTTP server. None of that changes the
structure — each resource just adds one more block to the same
top-to-bottom sequence:

```go
p.Go(func(ctx context.Context) error {
    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), r.Config.Server.ShutdownTimeout)
    defer cancel()

    var errs []error

    // 1. Stop accepting new HTTP requests; let in-flight finish.
    logger.Info("http server shutting down")
    if err := srv.Shutdown(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("http shutdown: %w", err))
    }

    // 2. Tell the background worker to stop pulling new jobs, let it
    //    finish the one it's on. Worker may still talk to Kafka / DB
    //    while draining, so it has to stop before them.
    logger.Info("worker stopping")
    if err := worker.Stop(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("worker stop: %w", err))
    }

    // 3. Flush the outbound producer so buffered messages land.
    logger.Info("kafka producer flushing")
    if err := producer.Flush(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("kafka flush: %w", err))
    }

    // 4. Close the cache. Nothing else reads from it now.
    logger.Info("cache closing")
    if err := cache.Close(); err != nil {
        errs = append(errs, fmt.Errorf("cache close: %w", err))
    }

    // 5. Close database pools last. Everything above depended on them.
    logger.Info("read-replica pool closing")
    replica.Close()
    logger.Info("primary pool closing")
    pg.Close()

    return errors.Join(errs...)
})
```

Three things to notice about how the pattern stays consistent:

- **Order is governed by dependency, not convenience.** The rule is
  simple: if A might talk to B while winding down, A stops first.
  Handlers talk to the pool → HTTP drains before the pool closes. The
  worker writes to Kafka *and* the DB → worker stops before both.
  Caches sit in front of the primary → cache closes before the pool.
  Reading the sequence top-to-bottom is the same as reading the
  dependency graph from the top down.

- **Every fallible step captures into `errs`, never returns early.** A
  timed-out HTTP drain and a Kafka flush failure might both happen on
  the same shutdown — `errors.Join` surfaces both. An early return
  would hide whichever one happened second and, worse, skip the
  cleanup that follows. The pattern guarantees every step runs.

- **The goroutine count doesn't change.** Even with five resources,
  there are still exactly two pool goroutines: one serving, one
  orchestrating teardown. Resources aren't each their own goroutine
  with their own shutdown logic; they're serialised steps within the
  single shutdown goroutine. That keeps the teardown sequence
  inspectable from one file instead of scattered across every package
  that happens to own a resource.

If a step genuinely needs to run concurrently with another (e.g. two
independent downstream clients that can flush in parallel), the shape
is a nested `errgroup.Group` or `conc.WaitGroup` inside that step —
contained, still surfacing its combined error back into `errs`. The
top-level sequence stays serial.

## Why this shape

- **One-way error flow.** If either goroutine returns an error, the other
  one winds down automatically via `WithCancelOnError`. There's no
  hand-rolled "serving failed, also stop trying to shut down" logic to
  get wrong.
- **Signals are not special.** The shutdown goroutine doesn't care
  whether its context was cancelled by `SIGTERM` or by a serve error —
  either way, it calls `srv.Shutdown`. You get the same drain behaviour
  whether the OS is stopping the process or something in-process is.
- **Stays a library, not a framework.** `Run(ctx)` is an ordinary
  function that takes a context and returns an error. Tests can drive
  it with `context.WithCancel`; another process could embed it. The
  signal-handling stays in `main`, where it belongs.

`conc/pool` is doing the same job an `errgroup.Group` would — pick
either; this repo happens to use `conc` for its slightly cleaner API.
