# Extensions

An extension is a folder with a file `extension.yaml`. It adds something to Mitoshi without a change of its code and without a restart: put the folder in the directory of extensions and it works a few seconds later, change it and the new version takes over, take it away and nothing of it stays.

Open **Settings**, Connections, **Extensions** (`/settings/extensions`) to see what is installed. Each extension is a row with a switch and what it adds; a click opens it, with what it did since the server started, the digest of its files and, for one that does not load, what is wrong and where.

## What an extension can add

| Kind | What it adds | As data, or a program |
|---|---|---|
| `rules` | A detector: a finding for a job or a step by its name, its result, or the time and memory it takes | Data |
| `detectors` | A detector that a condition cannot describe | A program that reads the run and writes findings |
| `readers` | Test results from a report of a tool that Mitoshi does not know | A mapping from JSON, NDJSON or XML, or a program |
| `sinks` | A message to a chat, a ticket system or an endpoint of your own | A template of the body, with an address from a variable or a secret file |
| `panels` | A chart on Home, on a repository or on a run | A title, a query and a form |
| `prices` | What a minute of your own runners costs | Data |
| `links` | A link from a repository, a run, a job, a test or a pull request to another tool | An address with places such as `{run_id}`. The link is not shown while a place has no value, such as `{completed_ms}` of a run that has not ended |

Prefer data. A program is for what data cannot say, and a team server runs none until its operator allows them.

## The first one

```sh
mkdir -p ~/.config/mitoshi/extensions && cd ~/.config/mitoshi
mitoshi extension new detector slow-install --dir extensions
mitoshi extension check extensions/slow-install
```

`new` writes a folder that works as it is; add `--program` to a detector or a test reader to start from a program. `check` says what is wrong and where, and runs the extension on a made-up run or on its own `samples`, without sending anything. `mitoshi extension list` prints what is in the directory.

A rule in full:

```yaml
schema: mitoshi.extension/1
name: slow-install
version: 0.1.0
description: Says which steps install packages for too long.
rules:
  - id: INSTALL001
    title: Installing the packages takes too long
    severity: medium
    when:
      step_name: "(?i)install"
      duration_s: ">120"
    action: Keep the packages in a cache between the runs.
```

Its findings carry the name of the extension: `slow-install:INSTALL001`. The keys of every kind are in [`extension.schema.json`](../extension.schema.json), which an editor can check while you type.

## Five to copy

[`examples/extensions`](../../examples/extensions) holds a rule, a detector program, a reader for Robot Framework, a destination for Google Chat and links to a log system. A test drops each one into a running server, changes it, breaks it and removes it.

## When something is wrong

| What you see | What it means |
|---|---|
| No word, only what it adds | This version is in force |
| **Broken** | This version has a mistake, named with its file and line. The last version that was right stays in force |
| **Refused** | The operator does not allow it: it runs a program and `programs` is `false`, or its digest is not the pinned one |
| **Off** | Somebody switched it off here. It stays off, also when its folder is replaced |

The server looks at the folder every few seconds. **Read it now** looks at once.

## A test reader

A mapping says where the tests are in the report, and which words mean passed and failed. This one reads the `output.xml` of Robot Framework:

```yaml
readers:
  - id: output
    files: ["output.xml"]
    artifacts: ["robot*"]
    format: xml
    tests: "**.test"
    fields: { name: "@name", suite: ^.@name, duration_s: status.@elapsed, message: status }
    status: { from: status.@status, passed: PASS, failed: FAIL, skipped: SKIP }
```

A path walks down by names joined with dots. `@name` is an attribute of XML, `*` is any one name, `**` any depth, and `^` goes one step up. The results appear in the **Tests** tab of the run, under the name of the extension and with the message of each failure, and in the pages about tests.

A run that was read before the extension came, or before it changed, is read again when you open it. Until then the lists show what was read the first time. A run whose artifacts have expired keeps the results it has.

## A destination

A destination of alerts is an entry of `sinks`. Its body is a template over the event: `{{.run.repo}}`, `{{.run.workflow}}`, `{{.run.conclusion}}`, `{{range first 5 .findings}}`. Each value is escaped for the place it stands in, and `plain` takes the signs of a chat markup out of text that came from a run. The address comes from a variable whose name starts with `MITOSHI_EXT_`, or from a file in the directory of secrets; it is never written in the manifest and never shown in full.

A local server that reads GitHub only on demand does not notice a run that ends, so its destinations stay silent, except for a run you [follow](03-the-portal.md#follow-a-run). Start it with `mitoshi serve --sync background` to hear about every run. A test message, on the [Alerting](21-alerting.md) page, works in both modes.

## On a team server

- Whoever can write in the directory can add an extension, so give that right to the people who may configure the server. There is no way to upload one through the page.
- Programs are off until `extensions.programs: true`. They run without a shell and with an empty environment, with a limit on time, output and how many run at once; the rights are the ones of the user that runs the server.
- `pins` and `pinned_only` accept only the content you reviewed.
- Every load, change, removal, refusal and switch is in the audit log with the digest.

The keys and the limits are in [CONFIG.md](../CONFIG.md#extensions), and what an extension can and cannot do in the [security model](../SECURITY-MODEL.md#extensions).
