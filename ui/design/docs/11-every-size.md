# Every size

Every screen works on a phone, a tablet, a laptop and a wide screen. This page is the one place that says how. The numbers live in one file, `src/styles/fit.css`.

**One page, never two.** A screen has one file and one set of words. The page asks how much room it has and arranges itself. There is no phone version of anything, and no code asks which device it is on.

| Name | Width of the page | What changes |
| --- | --- | --- |
| Phone | up to 699 px | One column, 16 px at each side. Main buttons fill the width. A dialog comes up from the bottom |
| Tablet | 700 to 1,099 px | One or two columns, 24 px at each side |
| Laptop | 1,100 to 1,679 px | The full arrangement, with the console's menu at the side |
| Wide | 1,680 px and up | The same arrangement in the middle, with room around it. Lines of text don't get longer |

## The rules

1. **The page never slides sideways.** A row of tabs or a block of code may slide inside its own box.
2. **Nothing is cut off, and nothing is left out.** Every word and every action on the laptop page is on the phone page too. If something doesn't fit, it moves under, it doesn't disappear.
3. **The logo and the name of the surface stay in view** at the top, at every width.
4. **The stop is always in view** on every console page, at every width, without opening a menu.
5. **The one decision of a page stays at the bottom of a phone**, where a thumb is: No and Yes, Stop, Override, Record outcome. Use `<Actions reach>`. No and Yes stay the same size and side by side.
6. **The menu goes behind one button** under 1,100 px, at the top left. It holds everything the laptop page has: the places, help and the account.
7. **A table becomes cards** when it has less room than its columns need. Each card starts with the first cell, and every other cell says which column it came from. Never drop a column, and never make the page slide to show one.
8. **Side by side becomes one under the other** when each piece would have less room than it needs, in the order a person reads.
9. **A wide drawing gives way to a list with the same words** before its text gets smaller than 10 px.
10. **Buttons are at least 44 px high** under 1,100 px. A link inside a sentence is the one exception.
11. **Headlines shrink with the page.** Text to read is never under 13 px, and labels never under 12 px.
12. **Widths belong to the room, not to the window.** `fit.css` uses container queries on the element with the class `page`, and on the box a table, a drawing or a set of columns sits in. Don't add an `@media` rule for a width.
13. **No width on a screen.** Give a part a share or a limit (`max-width`), never a fixed width in px.

## Before a screen counts as done

`npm run fit` opens every page of the design in a real browser at 360, 390, 820, 1,280, 1,440 and 1,920 px. `npm run fit -- --built` does the same with the screens that are built. It fails when a page slides sideways, when words leave the page, are cut off, lie on or touch each other or are too small, when there's an empty gap of 260 px on a phone or 320 px on anything wider, when something is hard to press, when the logo or the stop isn't in view, or when a picture is missing. `npm run fit -- --pictures fit` also saves a picture of each page at four widths.

The check can't see whether a page looks right. Look at the pictures at 390, 820, 1,440 and 1,920 px, and try 200% zoom.
