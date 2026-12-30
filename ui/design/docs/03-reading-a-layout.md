# Reading a layout file

Each file in `design/layouts` is one state of one screen, written out by the same script that drew it. The numbers are exact. Indenting shows what sits inside what.

```
row "Request" · 1144×448.7 · justify between · align start  @260,197.9
  col "What changes" · 760×448.7 · gap 20
    text ui-strong ink "Can it be undone?"
    text ui ink "Yes, by changing it back." w=740
    <Button> "Decide" kind=secondary → console-approval
```

| You read | It means |
| --- | --- |
| `row`, `col` | `display: flex`, sideways or downwards. A column can be a grid |
| `"Request"` | A name for people. Never print it |
| `1144×448.7` | Width and height, in px. Set the width where it holds a shape. Let the height follow from what's inside |
| `gap 20` | `gap: 20px` |
| `pad 14 20 14 24` | Padding: top, right, bottom, left |
| `justify`, `align` | As in CSS. Nothing written means start |
| `bg`, `border`, colour names | A variable in `tokens.css`: `mist` is `var(--mist)` |
| `border-top 1 hair` | A line on one side |
| `text ui-strong ink "…"` | Words, in the class `ui-strong`, in the colour `ink` |
| `w=740` | The words wrap at this width |
| `⏎` | A line break that belongs to the design |
| `@260,197.9` | Where it starts on the page. Only on the outer pieces, to check yourself |
| `placed at 0,69:` | Sits on top at that point, from its parent's corner |
| `<Button> …` | A part in `src/parts`. The rest of the line is its props |
| `→ console-approval` | Pressing it opens that screen: `url("console-approval")` |
| `says "…"` | What pressing it does. A note for you, never words for the page |
| `drawing drawings/x.svg` | Rebuild it as a small component with real text. The file in `design/drawings` is the reference, not something to import |
| `<Art> file="…" 420×260 focus .5 .5` | `Art` in `src/parts`, with a file from `public/art` |
| `gradient bottom-to-top 0% black 0.75, 100% black 0` | Painted over the picture. The first stop is where it starts |
| `shadow 0 24 60 0.35` | `0 24px 60px rgb(15 8 5 / 0.35)` |
| `<Shade>` | The dark layer behind a dialog. `Dialog` draws it |

## Three things that catch people out

**Lines and borders are inside the box.** In the design a border never adds to the size. So take it off the padding on that side: `pad 11` with `border-bottom 1` is `padding-bottom: 10px`. For a border all round, use `calc(8px - var(--edge))`. The shared parts already do this. In a bar with things centred in it, add the border's 1px at the top (`padding-top: 1px`), or they sit half a pixel high.

**A dialog's layout has the page behind it first.** The part you build is under the second or third `placed at`. The page behind is the real screen, already built.

**A table's cells come row by row.** The columns, their widths and the row padding are on the `<Table>` line. `TwoLines` is the usual first cell. A `row → somewhere` means the whole row can be pressed.

## Names that differ from the props

| In a layout | In code |
| --- | --- |
| `<Button> kind=off` | `disabled` |
| `<Field> … select` | `options={[…]}` |
| `<Field> h=92` | `height={92}`, a box for several lines |
| `<Details> style=` and `values=` | `look` and `valueLook` |
| `<Empty> words-w=` | `wordsWidth` |
| `<Notice>` with lines under it | They are its `acts` |
| `<Mark> bg=…` | `ground` |
| `<Sidebar>` and `<TopBar>` | `ConsoleShell`, with `place`, `page` and `status`. `no-counts` is `counts={false}` |
