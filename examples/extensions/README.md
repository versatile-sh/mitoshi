# Example extensions

Five small extensions. Copy a folder into `~/.config/mitoshi/extensions`, or on a team server into `extensions` beside the file that `actions_config` names, and it is in force a few seconds later, with no restart. Take the folder away and nothing of it stays.

| Folder | Kind | What it does |
| --- | --- | --- |
| [`slow-tests`](slow-tests) | detector, a rule | Flags a job with tests that takes longer than it should |
| [`one-long-step`](one-long-step) | detector, a program | Flags a job that is nearly all one step |
| [`robot-framework`](robot-framework) | test reader, a mapping | Reads the `output.xml` of Robot Framework |
| [`google-chat`](google-chat) | sink, a template | Tells a space of Google Chat about failed runs and high findings |
| [`log-search`](log-search) | link | Opens your log system for a repository, a pull request, a run or a job |

Look at what one would do before you install it:

```sh
mitoshi extension check examples/extensions/robot-framework
```

The guide is [`docs/guide/31-extensions.md`](../../docs/guide/31-extensions.md). Every example is dropped into a running server, changed, broken and removed by `internal/server/examples_test.go`.
