# Release notes

Write each app release under a version heading in the root `CHANGELOG.md`.
The release workflow extracts the matching section and combines it with
GitHub's automatically generated commit notes. The workflow publishes a
regular GitHub Release; include `Alpha` in the heading for an alpha version.

The app version lives in the root `VERSION` file. Update that one file and
create a matching tag, such as `v0.2.2-alpha`; the workflow rejects a tag that
differs from it. `make build` syncs the Go embed and Wails build metadata from
`VERSION` automatically.
