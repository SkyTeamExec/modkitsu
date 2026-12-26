# Security

## How to report

Please **do not open an issue**. Use
[Report a vulnerability](https://github.com/SkyTeamExec/modkitsu/security/advisories/new): only the
maintainers can read it. Say what you found, how to repeat it, and what somebody could do with it.

We name you in the advisory if you want that. There is no bounty.

A **malicious mod** on the website is not a flaw in the code: use "Report" on its page.

## What gets fixes

| Version | Fixes |
| --- | --- |
| `main` and the newest release | yes |
| anything older | no: please update |

## Looking for problems

Try things out on [your own copy](docs/development.md), not on the public website. There, please do not
read or change what belongs to others, do not upload live malware, and do not slow it down.

Worth a look: getting a file out of quarantine, escaping the scanner, crossing from one project's team
to another, two-factor and session handling, and signed upload addresses.

## What we do

Every change is checked with govulncheck, CodeQL and Trivy, GitHub refuses pushes that contain known
kinds of secrets, and images are scanned and then signed with cosign. Services talk over mutual TLS and cannot change their own schema; the scanner has no way to the
internet.
