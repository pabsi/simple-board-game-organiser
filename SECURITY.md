# Security policy

## Supported versions

Only the latest commit on `main` gets security fixes.

## Scope

The app is meant for a home network. Only the Administration page (players and settings, including the BoardGameGeek API key) is password-protected; anyone who can reach the app can read and change everything else. Do not expose it to the internet. Reports that only restate this are out of scope.

In scope, for example: another website reading or writing data through a visitor's browser, the picture fetcher requesting hosts other than the supported sites, injected script in pages, or data loss.

## Reporting a vulnerability

Open an issue in this repository. It is private, so only its collaborators can see it. Do not include real API keys, passwords or personal data in the report.
