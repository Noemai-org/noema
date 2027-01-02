# Every size

Every screen works on a phone, a tablet, a laptop and a wide screen. This page is the one place that says how. The rules for a narrower page stand in the style file of the part they belong to, under `@media`, and only at the widths here.

**One page, never two.** A screen has one file and one set of words. The page arranges itself. There is no phone version of anything, and no code asks which device it is on.

| Name | Width of the page | What changes |
| --- | --- | --- |
| Phone | up to 700 px | One column, 20 px at each side. A table is a list of blocks. A panel comes up from the bottom |
| Tablet | 701 to 1,100 px | The menu is behind a button, and what stands at the right of a page comes under it. 20 px at each side |
| Laptop | 1,101 px and up | The full arrangement, with the console's menu at the side |
| Wide | 1,680 px and up | The same arrangement. Lines of text don't get longer |

## The rules

1. **The page never slides sideways.** A row of tabs may slide inside its own box. Code wraps.
2. **Nothing is cut off, and nothing is left out.** Every word and every action on the laptop page is on the phone page too. If something doesn't fit, it moves under, it doesn't disappear.
3. **The logo and the name of the surface stay in view** at the top, at every width.
4. **The stop is always in view** on every console page, at every width, without opening a menu.
5. **The one decision of a page stays at the bottom of a phone**, where a thumb is: No and Yes, Stop, Override, Record outcome. Use `<Actions reach>`. No and Yes stay the same size and side by side.
6. **The menu goes behind one button** under 1,100 px, at the top left. It holds everything the laptop page has: the places, help and the account.
7. **A table becomes blocks** on a phone. Each block starts with the first cell, and every other cell says which column it came from. Never drop a column, and never make the page slide to show one.
8. **Side by side becomes one under the other** on a phone, in the order a person reads.
9. **A wide drawing gives way to its words** before its text gets smaller than 10 px.
10. **Buttons are at least 44 px high** under 1,100 px. A link inside a sentence is the one exception.
11. **Headlines shrink with the page.** Text to read is never under 13 px, and labels never under 12 px.
12. **Two widths, and no others: 700 and 1,100 px.** A part that needs to change does it at one of them, in its own style file. Don't add an `@media` rule to a screen.
13. **No width on a screen.** Give a part a share or a limit (`max-width`), never a fixed width in px.

## Before a screen counts as done

`npm run fit` opens every page of the design in a real browser at 360, 390, 820, 1,280, 1,440 and 1,920 px. `npm run fit -- --built` does the same with the screens that are built. It fails when a page slides sideways, when words leave the page, are cut off, lie on or touch each other or are too small, when there's an empty gap of 260 px on a phone or 320 px on anything wider, when something is hard to press, when the logo or the stop isn't in view, or when a picture is missing. `npm run fit -- --pictures fit` also saves a picture of each page at four widths.

The check can't see whether a page looks right. Look at the pictures at 390, 820, 1,440 and 1,920 px, and try 200% zoom.
