# Supported versions and fixes

> **Proposal, not in force.** This page is written for the owner of the project to accept, change or refuse. Until then the
> only promise is the one of [SECURITY.md](../SECURITY.md): the latest release receives security fixes, and before the first
> release only `main` does. Do not quote this page in a contract or a questionnaire while this notice is here.

## What a company asks

A company that installs Mitoshi has to plan its upgrades. It asks which versions get fixes, for how long, how fast, and how it
hears about them. These are the answers we propose.

## Which versions get fixes

| Version | What it gets | For how long |
| --- | --- | --- |
| The newest minor release (`1.8.x` when `1.8` is the newest) | Every fix | Until the next minor release |
| The minor release before it (`1.7.x`) | Fixes for security defects of any severity and for loss of data | 6 months after the newer one came out |
| The last minor release of the previous major version | Fixes for critical and high security defects | 12 months after the new major version came out |
| Anything older | Nothing | |

A version never gets less time than this. Its last day is written in the release notes on the day it is known, and at least 90
days before it arrives.

## What counts as a security fix

- A defect in the code of this repository.
- A new version of Go, of the base image or of a dependency, when the vulnerability in it can be reached from Mitoshi. When it
  cannot, the release gets a [vulnerability statement](VERIFY.md#vulnerability-statements) instead of a new build.

The time to a fix is the one of [SECURITY.md](../SECURITY.md#what-happens-next): 30 days for a critical or high severity and 90
days for the rest, from the day of the report. A fix that is known to be used in attacks is released as soon as it is tested.

## What a fix release changes

A patch release (`1.7.4` to `1.7.5`) holds the fix and nothing else: no new feature, no new setting that is required, no
database migration that the version before cannot read. A company can install it without a new approval of the product.

## How you hear about it

- A GitHub security advisory with a CVE for each vulnerability in this repository, on the day of the fix.
- The release notes name the advisory and say whether a person has to act.
- Watch the repository with "Releases" and "Security alerts". There is no list of installations, because Mitoshi reports to nobody.

## Upgrades

- From any supported version to the newest one directly.
- Back to the version before, when the release notes say that its database still serves it, which holds while a migration only adds. When a
  release breaks that, the way back is the [backup](DEPLOY.md#upgrades).
- A setting that goes away works for one more minor release and warns in the log.

## What it costs to accept this

This is what the owner takes on, in work:

- A release branch for the previous minor version and one for the previous major version, with the full CI on each fix.
- A fix is written on `main` and carried to at most two branches.
- The checks for known vulnerabilities (`ci.yml`, `security.yml`) also run on the release branches.
- Two people can publish a release, so that a fix does not wait for one of them.

If that is too much for now, a smaller promise that companies still accept is: the newest minor release, plus 90 days for the one
before it, critical and high severity only.
