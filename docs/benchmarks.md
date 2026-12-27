# Benchmarks

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

Reproduce with `jerformance benchmark` (under a minute). It uses a temporary queue, not yours. Six identical jobs, each hashing 64 MB repeatedly on several threads, start at once; three rounds without and three with Jerformance, in alternating order. Meanwhile a small single-threaded task runs every 40 ms and is timed.

## Result, 27 December 2026

Laptop, Windows 11 Pro, balanced profile, normal desktop programs open.

windows/amd64, 16 logical cores, 15.7 GB. 6 jobs with 8 threads each, heavy limit 1, 3 rounds per side.

| Median over rounds | Without | With | Change |
|---|---|---|---|
| All jobs finished after | 3.7 s | 7.5 s | +103% |
| Small foreground task, p50 | 2.0 ms | 1.8 ms | -11% |
| Small foreground task, p95 | 19.6 ms | 2.5 ms | -87% |
| Small foreground task, worst | 2066.5 ms | 4.0 ms | -100% |
| CPU average | 95.9 % | 49.7 % | -48% |
| Least available memory | 2.4 GB | 2.5 GB | +2% |
| Job start delay, p50 | 0.0 s | 4.2 s | +36258% |
| Job start delay, worst | 0.0 s | 6.6 s | +46951% |

Small foreground task on the idle machine: p50 0.0 ms, p95 2.4 ms.
Hook cost: light command p50 10 ms, p95 15 ms; heavy command with a free queue p50 56 ms, p95 66 ms. Starting any process here costs p50 10 ms.
Not measured: Jerformance's own CPU use while waiting, energy use, temperature effect.

## Reading it

- **Worse:** the jobs together took about twice as long. These jobs use the processor fully, so running them side by side is faster in total. The queue also costs a short gap between jobs.
- **Better:** the small task stayed near its idle speed. Without the queue its worst delay was about two seconds.
- The benefit depends on the workload. Jobs that fill memory were not measured.
- Windows' clock is coarse for tasks of about 1 ms, which is why the idle median reads 0.0.
- One computer and three rounds per side are a small sample.
