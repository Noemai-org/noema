# Every screen, its address and its states

Made from `design/routes.json`, which also lists the parts, drawings, artwork and links of each state. A state’s name is its file name in `design/pictures`, `design/layouts`, `design/words` and `design/screens`.

An address that names something unknown shows the nearest designed answer: `console-noaccess` in the console, `person-confirm--notyours` on the person’s page.

The addresses are proposals: the design doesn’t set any. Change one in `design/routes.json` and `src/routes.ts` together.


## Account

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Sign in** `account-signin` | `/account/sign-in` | 10 | `account-signin` as it opens<br>`account-signin--wrong` It didn’t match<br>`account-signin--wait` Too many tries<br>`account-signin--ended` Your session ended<br>`account-signin--down` Sign-in isn’t working<br>`account-signin--nothing` Nothing to open |
| **Sign in with a code** `account-code` | `/account/sign-in/code` | 10 | `account-code` as it opens<br>`account-code--wrong` It didn’t match |
| **Second step** `account-second` | `/account/second-step` | 10 | `account-second` as it opens<br>`account-second--wrong` It didn’t match<br>`account-second--lost` Without your phone<br>`account-second--setup` Turning it on<br>`account-second--codes` Your recovery codes |
| **Choose where to go** `account-pick` | `/account/workspaces` | 10 | `account-pick` as it opens |
| **Create an account** `account-signup` | `/account/create` | 10 | `account-signup` as it opens<br>`account-signup--error` A field needs fixing<br>`account-signup--invited` You were invited<br>`account-signup--old` Invitation ended |
| **Confirm your email** `account-verify` | `/account/confirm-email` | 10 | `account-verify` as it opens<br>`account-verify--wrong` It didn’t match |
| **Forgotten password** `account-recover` | `/account/new-password` | 10 | `account-recover` as it opens<br>`account-recover--sent` Link sent<br>`account-recover--new` Choose a new one<br>`account-recover--done` Saved<br>`account-recover--old` Link ended |
| **Password and sign-ins** `account-security` | `/account/security` | 10 | `account-security` as it opens |

## Login

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Emergency stop** `login-stop` | `/emergency-stop` | 4 | `login-stop` as it opens<br>`login-stop--done` Stopped<br>`login-stop--notdelivered` It hasn’t arrived<br>`login-stop--phone` On a phone<br>`login-stop--phonedone` On a phone, stopped<br>`login-stop--phonenot` On a phone, not everywhere yet |

## Console

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Home** `console-home` | `/console` | 3 | `console-home` as it opens<br>`console-home--first` First day<br>`console-home--quiet` Nothing waiting<br>`console-home--partial` Part of it is unavailable |
| **All actions** `console-actions` | `/console/actions` | 3 | `console-actions` as it opens<br>`console-actions--refused` Refused only<br>`console-actions--loading` Loading<br>`console-actions--empty` Nothing yet |
| **One action** `console-action` | `/console/actions/:actionId` | 2 | `console-action--didnot` Verified: did not happen<br>`console-action--shadow` Watched only<br>`console-action--verified` Verified: happened<br>`console-action--unknown` Sent, result unknown<br>`console-action--refused` Refused<br>`console-action--waiting` Waiting for a person<br>`console-action--inprogress` In progress<br>`console-action--handedoff` Handed off<br>`console-action--expired` Expired<br>`console-action--answered` Answered, with no action |
| **Approvals** `console-approvals` | `/console/approvals` | 3 | `console-approvals` as it opens<br>`console-approvals--empty` Nothing waiting<br>`console-approvals--phone` On a phone<br>`console-approvals--phoneempty` On a phone, nothing waiting |
| **One request for a yes** `console-approval` | `/console/approvals/:actionId` | 3 | `console-approval` as it opens<br>`console-approval--note` Agent’s note opened<br>`console-approval--changed` It changed while you read<br>`console-approval--own` You’re too close to it<br>`console-approval--yes` You said yes<br>`console-approval--no` You said no<br>`console-approval--phone` On a phone<br>`console-approval--phonechanged` On a phone, it changed<br>`console-approval--phoneyes` On a phone, you said yes<br>`console-approval--phoneno` On a phone, you said no |
| **Held** `console-held` | `/console/held` | 3 | `console-held` as it opens<br>`console-held--empty` Nothing held |
| **One held action** `console-held-action` | `/console/held/:actionId` | 3 | `console-held-action` as it opens<br>`console-held-action--before` Held before sending<br>`console-held-action--override` Override<br>`console-held-action--refuse` Refuse<br>`console-held-action--overridden` Override recorded<br>`console-held-action--refused` Refused by you<br>`console-held-action--recheck` Re-check now<br>`console-held-action--rechecked` Checked again<br>`console-held-action--record` Record outcome<br>`console-held-action--recorded` Outcome recorded |
| **Handoffs** `console-handoffs` | `/console/handoffs` | 3 | `console-handoffs` as it opens<br>`console-handoffs--empty` None yet |
| **One handoff** `console-handoff` | `/console/handoffs/:actionId` | 3 | `console-handoff` as it opens<br>`console-handoff--opened` Opened |
| **Agents** `console-agents` | `/console/agents` | 5 | `console-agents` as it opens<br>`console-agents--empty` None yet |
| **One agent** `console-agent` | `/console/agents/:agentId` | 5 | `console-agent` as it opens<br>`console-agent--power` What it can really do<br>`console-agent--alone` Can it act alone?<br>`console-agent--manage` Stop or change it<br>`console-agent--suspended` Suspended |
| **Register an agent** `console-register` | `/console/agents/register` | 5 | `console-register` as it opens |
| **Makers** `console-makers` | `/console/makers` | 5 | `console-makers` as it opens |
| **Policy** `console-policy` | `/console/policy` | 5 | `console-policy` as it opens<br>`console-policy--empty` None yet |
| **Try a change first** `console-draft` | `/console/policy/draft` | 5 | `console-draft` as it opens |
| **Limits** `console-limits` | `/console/limits` | 5 | `console-limits` as it opens<br>`console-limits--incomplete` Two are missing |
| **Readiness** `console-readiness` | `/console/readiness` | 5 | `console-readiness` as it opens |
| **Systems** `console-systems` | `/console/systems` | 6 | `console-systems` as it opens |
| **One system** `console-system` | `/console/systems/:systemId` | 6 | `console-system` as it opens<br>`console-system--around` Someone went around us |
| **Health** `console-health` | `/console/health` | 6 | `console-health` as it opens<br>`console-health--dropped` Asking about everything |
| **Receipts** `console-receipts` | `/console/receipts` | 6 | `console-receipts` as it opens |
| **One receipt** `console-receipt` | `/console/receipts/:receiptId` | 6 | `console-receipt` as it opens<br>`console-receipt--not` It did not happen<br>`console-receipt--noproof` Proves nothing happened yet<br>`console-receipt--altered` Someone changed it |
| **Export** `console-export` | `/console/export` | 6 | `console-export` as it opens<br>`console-export--ready` Ready to download |
| **Measures** `console-measures` | `/console/measures` | 6 | `console-measures` as it opens |
| **People and roles** `console-settings` | `/console/settings/people` | 6 | `console-settings` as it opens |
| **Setup** `console-setup` | `/console/settings/setup` | 6 | `console-setup` as it opens<br>`console-setup--failed` A check failed<br>`console-setup--done` All nine done |
| **Retention and time** `console-retention` | `/console/settings/retention` | 6 | `console-retention` as it opens |
| **Who looked** `console-log` | `/console/settings/who-looked` | 6 | `console-log` as it opens |
| **Support access** `console-access` | `/console/settings/support-access` | 6 | `console-access` as it opens<br>`console-access--grant` Letting someone in<br>`console-access--live` Someone is looking |
| **Stop everything** `console-stop` | `/console/stop` | 4 | `console-stop` as it opens<br>`console-stop--count` Numbers not in yet<br>`console-stop--one` Stop one thing<br>`console-stop--finishing` Pausing<br>`console-stop--settled` Paused, one not known<br>`console-stop--paused` Paused<br>`console-stop--notdelivered` It hasn’t arrived everywhere<br>`console-stop--unread` We can’t read it<br>`console-stop--phone` On a phone<br>`console-stop--phonepausing` On a phone, pausing<br>`console-stop--phonenot` On a phone, not everywhere yet |
| **Start again** `console-lift` | `/console/stop/lift` | 4 | `console-lift` as it opens<br>`console-lift--norole` You can’t start them<br>`console-lift--phone` On a phone |
| **Sign in again** `console-reauth` | `/console/sign-in-again` | 4 | `console-reauth` as it opens<br>`console-reauth--approve` For a yes<br>`console-reauth--export` For an export<br>`console-reauth--support` To let support in<br>`console-reauth--lift` To start again<br>`console-reauth--done` Done<br>`console-reauth--failed` It didn’t work<br>`console-reauth--phone` On a phone, for a yes |
| **Search** `console-search` | `/console/search` | 4 | `console-search` as it opens<br>`console-search--none` Nothing found<br>`console-search--keys` Shortcuts |
| **You** `console-you` | `/console/you` | 4 | `console-you` as it opens |
| **Nothing here** `console-noaccess` | `/console/nothing-here` | 4 | `console-noaccess` as it opens |

## Person’s page

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Your page** `person-home` | `/me` | 7 | `person-home` as it opens<br>`person-home--quiet` Nothing waiting<br>`person-home--down` Unavailable |
| **A request for your yes** `person-confirm` | `/me/requests/:requestId` | 7 | `person-confirm` as it opens<br>`person-confirm--twice` A bigger order than usual<br>`person-confirm--strong` Sign in again first<br>`person-confirm--changed` It changed<br>`person-confirm--old` Out of date<br>`person-confirm--answered` Already answered<br>`person-confirm--notyours` Nothing here<br>`person-confirm--access` As a system’s owner<br>`person-confirm--phone` On a phone |
| **After you answer** `person-after` | `/me/requests/:requestId/after` | 7 | `person-after` as it opens<br>`person-after--slow` Taking longer<br>`person-after--done` Done<br>`person-after--notdone` It didn’t happen<br>`person-after--notsent` Not sent<br>`person-after--no` You said no |
| **Done in your name** `person-activity` | `/me/activity` | 7 | `person-activity` as it opens<br>`person-activity--empty` Nothing yet |
| **A receipt** `person-receipt` | `/me/receipts/:receiptId` | 7 | `person-receipt` as it opens<br>`person-receipt--not` It didn’t happen<br>`person-receipt--refused` Refused |
| **Your agents** `person-agents` | `/me/agents` | 7 | `person-agents` as it opens<br>`person-agents--paused` One paused<br>`person-agents--stopped` Stopped by Halden |
| **Connect an agent** `person-connect` | `/me/agents/connect` | 7 | `person-connect` as it opens<br>`person-connect--done` Connected<br>`person-connect--unreviewed` Maker not reviewed |
| **Act without asking?** `person-alone` | `/me/agents/act-without-asking` | 7 | `person-alone` as it opens |
| **Something wrong?** `person-report` | `/me/report` | 7 | `person-report` as it opens<br>`person-report--sent` Reported |

## Sandbox

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Your sandbox** `sandbox-home` | `/sandbox` | 8 | `sandbox-home` as it opens<br>`sandbox-home--done` First order done<br>`sandbox-home--reset` Starting over<br>`sandbox-home--down` Unavailable |
| **Run an action** `sandbox-run` | `/sandbox/run` | 8 | `sandbox-run` as it opens<br>`sandbox-run--hold` Waiting for a yes<br>`sandbox-run--unknown` The answer is lost<br>`sandbox-run--done` It happened<br>`sandbox-run--refused` Refused |
| **Break it** `sandbox-break` | `/sandbox/break-it` | 8 | `sandbox-break` as it opens<br>`sandbox-break--running` Running<br>`sandbox-break--results` Results |
| **Requests** `sandbox-logs` | `/sandbox/requests` | 8 | `sandbox-logs` as it opens<br>`sandbox-logs--empty` None yet |
| **One request, in full** `sandbox-record` | `/sandbox/requests/:requestId` | 8 | `sandbox-record` as it opens |
| **Keys** `sandbox-keys` | `/sandbox/keys` | 8 | `sandbox-keys` as it opens<br>`sandbox-keys--made` Just made |

## Developer portal

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Docs home** `docs-home` | `/docs` | 9 | `docs-home` as it opens |
| **Your first order** `docs-quickstart` | `/docs/your-first-order` | 9 | `docs-quickstart` as it opens |
| **One action, end to end** `docs-concept` | `/docs/one-action-end-to-end` | 9 | `docs-concept` as it opens |
| **When nobody answers** `docs-unknown` | `/docs/when-nobody-answers` | 9 | `docs-unknown` as it opens |
| **Handle every ending** `docs-recipe` | `/docs/handle-every-ending` | 9 | `docs-recipe` as it opens |
| **Write a connector** `docs-connector` | `/docs/write-a-connector` | 9 | `docs-connector` as it opens |
| **Five calls** `docs-api` | `/docs/five-calls` | 9 | `docs-api` as it opens |
| **Answers and reasons** `docs-reasons` | `/docs/answers-and-reasons` | 9 | `docs-reasons` as it opens |
| **MCP** `docs-mcp` | `/docs/mcp` | 9 | `docs-mcp` as it opens |
| **Check a receipt offline** `docs-verify` | `/docs/check-a-receipt-offline` | 9 | `docs-verify` as it opens |
| **Changelog** `docs-changelog` | `/docs/changelog` | 9 | `docs-changelog` as it opens |
| **Search the docs** `docs-search` | `/docs/search` | 9 | `docs-search` as it opens<br>`docs-search--none` Not there yet |
