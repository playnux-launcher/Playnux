# Release notes

To add a human-written introduction to an app release, add a Markdown file
named after its tag, for example `v0.2.0-alpha.md`. The release workflow reads
that file and combines it with GitHub's automatically generated commit notes.

The app version itself lives in `ui/internal/release/version.txt`. Update that
file and create a matching tag, such as `v0.2.0-alpha`; the workflow rejects a
tag that differs from the file.
