# Release notes

To add a human-written introduction to an app release, add a Markdown file
named after its tag, for example `v0.2.0-alpha.md`. The release workflow reads
that file and combines it with GitHub's automatically generated commit notes.
The workflow publishes it as a regular GitHub Release; write `Alpha` in the
notes when the tag is an alpha version.

The app version lives in the root `VERSION` file. Update that one file and
create a matching tag, such as `v0.2.0-alpha`; the workflow rejects a tag that
differs from it. `make build` syncs the Go embed and Wails build metadata from
`VERSION` automatically.
