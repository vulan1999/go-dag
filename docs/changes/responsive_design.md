# Responsive Design & Sticky Header/Footer

## Overview

Improved the UI for small screen sizes and ensured the header always stays at the top while the footer sits at the bottom of the viewport at minimum.

## Changes

### `web/static/css/styles.css`

- **Sticky header**: Added `position: sticky; top: 0; z-index: 100` to the `header` rule so it stays visible while scrolling.
- **Footer always at bottom**: Applied the flexbox column layout pattern:
  - `html, body { height: 100% }`
  - `body { display: flex; flex-direction: column }`
  - `main { flex: 1 }` — pushes the footer down when content is short.
- **Responsive breakpoints**:
  - `@media (max-width: 768px)`: Collapses the header nav to a column layout, reduces padding/font sizes, stacks form elements vertically.
  - `@media (max-width: 480px)`: Further reduces font sizes and padding for very small phones.
- **`.table-wrapper`**: Added `overflow-x: auto` wrapper so tables scroll horizontally on mobile instead of overflowing.

### `web/layouts/base.templ`

- Added ARIA landmark roles (`role="banner"`, `role="main"`, `role="contentinfo"`) for accessibility.
- Added `class="site-logo"` to the brand link in the header.

### `web/pages/pipelines.templ`

- Wrapped the pipelines `<table>` in `<div class="table-wrapper">` for horizontal scroll on small screens.

## Breakpoints

| Breakpoint | Target devices |
|---|---|
| Default (> 768px) | Desktop / tablet landscape |
| `max-width: 768px` | Tablet portrait / large phones |
| `max-width: 480px` | Small phones |

## Testing

- All existing tests continue to pass after the changes.
- `templ generate` regenerated 2 updated files.
