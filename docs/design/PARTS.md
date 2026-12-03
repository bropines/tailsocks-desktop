# Shared components

Components live in `crates/tailsocks-app/src/design/parts/`, one file per kind. Pages import from `design::parts`. Preview them with `tailsocks-desktop --demo --page parts`; the page requires `--demo`.

## Rules

- Show a name, state, control and at most one short value or status line. Put explanations in `info`, a details page or a confirmation dialog.
- An overflowing short line automatically appears in full behind the “i” button. Descriptions open on click, not hover, and do not move the page.
- Show errors and their reasons immediately. Security warnings always have a visible one-line `alert`, with details on click.
- Use `Row::blocked(Some("…"))` to explain an unavailable setting: the reason replaces the short line and “i” remains usable.
- State comes from the daemon, never from a click. Unknown is neither off nor empty.
- Pair color with text and distinct icon shapes. Support keyboard and screen readers; fit Russian and English in 560×420.
- Use `Tokens` for colors and dimensions; pages do not invent their own margins, spacing or borders.

## Components

| Component | Purpose |
|---|---|
| `info` | Clickable description; closes on Esc, a second click or outside click. Long text scrolls, including with arrows and Page Up/Down; each text line is a paragraph. |
| `setting_group` | Optional short heading and card of rows; draws separators. |
| `Row` | Row content: `new(name)`, `icon`, `line` or `state(Tone, …)`, `info`, `blocked`. |
| `Group::switch` | Switch; the entire row is clickable. |
| `Group::choice` | One choice; use segments for 2–3 short options, otherwise a list. Returns only a new value. |
| `Group::button` | Value in the short line and a button to change it. |
| `Group::link` | Page navigation; the whole row is clickable. |
| `Group::fact` | Name and value only. |
| `Group::custom` | Custom control of specified width; supply `accessible_name`. |
| `categories` | List of `Category` entries with icon, name and short line; returns the opened category. |
| `sub_header` | Category heading with Back button; returns `true` when clicked. |
| `tabs` | `Tab` entries, optionally with counts; wrap in narrow windows. Arrows, Home and End change tabs. |
| `power_button` | Large round button; `Power` supplies only `Home::power`, text comes from `Home::state`. Disabled without an action. |
| `empty_state` | Icon, title, short line and optional button. |
| `alert`, `screens::alerts` | One-line warning with details on click. |
| `notice` | Complete message, such as an error after a click. |
| `Dialog`, `choices` | Confirmation dialog; buttons remain visible and focus starts on the action that does nothing. |
| `radios`, `checkbox`, `combo`, `segments` | Choices outside `setting_group`. |
| `marked` | Outlines a row or heading whose text matches exactly, without moving content; can scroll to it. |
| `title`, `hint`, `gap`, `waiting` | Heading, explanation, block spacing and waiting indicator; waiting always has text. |

A row's name is its ID and must be unique within its group. Wrap groups with identical headings in `push_id`. An “i” inside `add_enabled_ui(false, …)` is disabled too; use `Row::blocked` instead.

`Power` has seven states. `Blocked` means connected but blocked by the kill switch; `NeedsLogin` also covers a device awaiting approval, with the text explaining what is needed. `design/widgets.rs` centers egui button and field text and supplies focus borders.
