---
name: ui-alignment
description: Use before and after any change to a screen in this repo (Admin, shop site `vendor.`, LIFF). Covers the user's rule that a fix is not done until the page matches its neighbours in layout, alignment and hierarchy, the shared patterns of each app, and the check at phone and desktop width.
---

# UX/UI alignment for SLUXPOP screens

The owner's rule (2026-12-16): don't fix only the easy part. Every screen change
is judged on UX/UI and alignment too: does it look and behave like the pages
around it, at phone and desktop width?

Why: a quick fix left the places page with a small card heading while every
other Admin page has a big page header. It worked, but it looked unfinished.

## Before changing a screen

1. Open two or three neighbouring pages of the same app and note their pattern:
   header, where the main button sits, list rows, empty and loading states.
2. Reuse the existing classes and components. Don't invent a new look for one
   page. If something new is needed, add it once to `styles.css` with a short
   comment, and use it everywhere it fits.
3. Plan the page's hierarchy: one page title, one main action, then content.

## Admin patterns (`apps/admin`)

- **Page frame:** `<main className="page narrow">` for forms and lists.
- **Page header:** `<div className="head">`, with `<h1>` plus a
  `<p className="muted small">` that says what the page is for. Page buttons sit
  on the right of the header.
  - At most one main `btn` per page, usually "+ เพิ่ม…".
  - Other header buttons are `btn ghost`, not `small`.
- **Cards:** `section.card` (add `form` when it holds inputs). Inside a card,
  headings are `h2` or `h3`, never `h1`.
- **Lists:** `ul.lines`, with each `li` as a `.line` row: name and meta in
  `.grow`, row actions on the right as `btn ghost small`, and `btn danger small`
  for delete.
  - Keep meta to one short line where possible.
  - Warnings go in a `pill` on their own line, not mid-row.
- **Tabs:** `.tt-tabs` with `role="tab"` and `aria-selected`. Each tab gets its
  own address (`#/section/<id>/<tab>`), and back must work.
- **Toggles and filters:** `.seg` buttons with `aria-pressed`.
- **Inline forms:** `.subform` under the row they change. Show the reason field
  first, then the action.
- **Status colours:** `pill open` is good, `pill draft` is a warning, and
  `warn-box` is a block warning. Colour never stands alone: always add a word.
- **Back link:** `.backlink` "‹ …" above the `h1` on a sub-page.
- **Page title** (`document.title`): the page or item name + " | Admin Console".

## Shop site (`apps/vendor`) and LIFF

- These are phone-first. Check at 375 px before desktop.
- Tap targets are at least 44 px.
- Tabs scroll sideways instead of wrapping.
- Use the same words as Admin for the same thing: สาขา, รหัสสาขา, Owner Admin,
  Branch, ปิดชั่วคราว.

## Words

- Use plain Thai with sentence-style labels. A button says exactly what happens.
- Write สถานที่ / ห้าง, not only ห้าง.
- A campaign (แคมเปญ) is a group of coupons (คูปอง).
- An empty state invites the next step. It doesn't just say "ไม่มี".

## After the change: verify before saying done

1. Open the page in the preview. Check it at 375 px (mobile preset) and at
   desktop.
2. Compare it side by side with a neighbouring page:
   - Same header size.
   - Same button style and position.
   - Same list row shape.
   - Same spacing.
3. Look for:
   - Text that wraps badly.
   - Buttons that jump to a new line.
   - Stray scrollbars.
   - Two main buttons.
   - Lone words.
   - Labels that don't match other pages.
4. Fix what you find in the same change, then take a screenshot as proof.
5. Formatting: run `npx prettier --single-quote --print-width 140` on new files
   only. Never run `prettier --write` on admin `App.tsx`, `Shell.tsx`, `api.ts`,
   or LIFF `main.js`.
