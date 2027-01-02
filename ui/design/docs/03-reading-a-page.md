# Reading a page of the design

Each file in `design/pages` is one state of one screen: a plain page that opens in any browser. It is the design at every width, so make the window narrower and see what moves. `11-every-size.md` says why.

It is made of the same classes as the parts in `src/parts`, so what you see is what the parts give you. Read the page's HTML for the arrangement, and use the part that has the same class.

| In the page | In code |
| --- | --- |
| `app`, `sidebar`, `topbar` | `<ConsoleShell>`. `bl` inside it is `<Brand>`, so a screen never adds one |
| `sub`, `chips` | `<PlaceTabs>`, `<Chips>` |
| `crumb`, `head`, `tags` | `<PageHead>`, with `back` and `tags` |
| `btn`, `btn line`, `btn red` | `<Button>`, `kind="line"`, `kind="stop"`, with `big` |
| `acts`, `acts bottom` | `<Actions>`, `<Actions reach>` |
| `u` | `<TextLink>` |
| `tag`, and `g`, `a`, `x`, `c` after it | `<Tag>`, in green, amber, red and rust |
| `note`, with the same letters | `<Notice>` |
| `sec` | `<Section>` |
| `withside`, `rail`, `box`, `box k` | `<WithSide>`, `<Box>`, `<Box dark>` |
| `facts`, `nums` | `<Facts>`, `<Figures>` |
| `t` | `<Table>` |
| `tri` | `<Comparison>` |
| `nine`, `track` | `<Steps>`, `<Track>` |
| `checks` | `<Checks>` |
| `field`, `choice` | `<Field>`, `<Choice>` |
| `sheet over` | `<Dialog>` |
| `empty` | `<Empty>`, with a file from `public/art` |
| `code`, `pre` | `<Listing>` |
| `f`, `s`, `m`, `b` | Quieter words, small words, a reference in the code typeface, strong words. They are in `src/styles/base.css` |

## Five things to know

**`data-note` says what a press does.** It is a note for you, and never words for the page. Until the behaviour is built, call `explain()` with it. `08-what-a-press-does.md` lists them all.

**A link is another state.** `href="console-approval.html"` is `url("console-approval")` in code. Never type an address.

**Some things are there twice.** The console's menu stands at the side and behind a button. Only one of them shows at a time. In code the second one carries `data-again`, so the word check counts it once.

**A word of the API is marked.** `code-words` is around what belongs to a contract: a request, a reply, an older decision word. It isn't our copy, so nobody rewrites it.

**A dialog's page has the page behind it first.** The page behind is the real screen, already built.
