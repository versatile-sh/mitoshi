### **CI** · failure · duration 12m 03s · machine time 41m 00s · cost $1.20 · could save 3m 00s ($0.40)

| Severity | What was found | Where | What to do | Could save | Check |
| --- | --- | --- | --- | --- | --- |
| high | **One of 2 jobs runs 2.7 times as long as the other**<br>It ran 13m 42s, the other 5m 01s, and the run waits for the slowest one (shards of one matrix). | portability (windows, 1) | Split the work by how long it takes, not by the number of files. | 2m 00s / $0.10 | PAR001 |

| Split jobs | Took | The longest | Evenly split | Even |
| --- | --- | --- | --- | --- |
| portability (windows) | 13m 42s, 5m 01s | 2.7 times the average | 5m 05s | no |

| Slowest steps | Job | Duration | Of its job | Against usual |
| --- | --- | --- | --- | --- |
| Run tests | build | 3m 20s | 80% | ▲ +30s |
| Lint | lint | 50s | 100% | ▼ -10s |
| Checkout | build | 5s | 2% | - |

Read from: github, what the machines measured. Not checked: Idle machine (no samples).
