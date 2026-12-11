# Changelog

## 0.2.0-alpha — Alpha

### Library and Big Picture

- Added controller-first Big Picture navigation, an on-screen keyboard, search,
  library filters, and smoother selection and carousel movement.
- Limited the Big Picture Recent section to the ten most recently played games.
- Improved visible-item artwork loading and caching to keep large libraries
  responsive.
- Added editable play time and last-played values, plus favorites and installed
  filters.

### Game details and integrations

- Added per-game plugin properties, including Steam app linking for ProtonDB.
- Added game compatibility details and persistent theme preferences.
- Disabled a plugin after a runtime failure, surfaced the failure in the app,
  and added a direct reporting path.
- Added process-level debug metrics and startup timing information.

The release workflow publishes this section with the automatically generated
commit notes. The root `VERSION` file is the app version source.
