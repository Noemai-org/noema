# Reading a page of the design

Each file in `design/pages` is one state of one screen: a plain page that opens in any browser. It is the design at every width, so make the window narrower and see what moves. `11-every-size.md` says why.

It is made of the same classes as the parts in `src/parts`, so what you see is what the parts give you. Read the page's HTML for the arrangement, and use the part that has the same class.

| In the page | In code |
| --- | --- |
| `btn btn-primary` and its kin | `<Button kind="primary">`, with `big` and `full` |
| `acts`, `acts bottom` | `<Actions>`, `<Actions reach>` |
| `tbl` | `<Table>`. The first cell is usually `<TwoLines>` |
| `cmp` | `<Comparison>` |
| `steps` | `<Steps>` |
| `kv` | `<Details>` |
| `notice notice-amber` | `<Notice kind="amber">` |
| `state state-unknown` | `<State state="unknown">` |
| `tag`, `mode` | `<Tag>`, `<Mode>`, `<Outcome>` |
| `head` | `<PageHead>` |
| `sec-head` and what follows | `<Section>` |
| `cols` | `<Columns>` |
| `field`, `choice`, `tick` | `<Field>`, `<Choice>`, `<Tick>` |
| `empty` | `<Empty>` |
| `dialog` | `<Dialog>` |
| `art` | `<Art>`, with a file from `public/art` |
| `brandline` | `<Brand>`. It is in the frame, so a screen never adds it |
| `app`, `topbar`, `sidebar` | The frame of a console page |
| `g16`, `mw560`, `pt24` | A gap of 16, a widest width of 560, 24 above. They are in `src/styles/layout.css` |

## Four things to know

**`data-note` says what a press does.** It is a note for you, and never words for the page. Until the behaviour is built, call `explain()` with it. `08-what-a-press-does.md` lists them all.

**A link is another state.** `href="console-approval.html"` is `url("console-approval")` in code. Never type an address.

**Some things are there twice.** A wide drawing has a list beside it with the same words, and the menu stands at the side and behind a button. Only one of them shows. In code the second one carries `data-again`, so the word check counts it once.

**A dialog's page has the page behind it first.** The page behind is the real screen, already built.
