# Every screen, its address and its states

Made from `design/routes.json`, the list of screens, which also has the parts, artwork and links of each state, and who each screen is for. A state’s name is its file name in `design/pages`.

A link to a screen that is not listed here goes to the website’s repository.

The addresses are proposals: the design doesn’t set any. Change one in `design/routes.json` and `src/routes.ts` together.

## Accounts

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Sign in** `account-signin` | `/account/sign-in` | 10 | `account-signin` as it opens<br>`account-signin--wrong` It didn’t match<br>`account-signin--wait` Too many tries<br>`account-signin--ended` Your session ended<br>`account-signin--down` Sign-in isn’t working<br>`account-signin--nothing` Nothing to open |
| **Sign in with a code** `account-code` | `/account/sign-in/code` | 10 | `account-code` as it opens<br>`account-code--wrong` It didn’t match |
| **Second step** `account-second` | `/account/second-step` | 10 | `account-second` as it opens<br>`account-second--wrong` It didn’t match<br>`account-second--lost` Without your phone<br>`account-second--setup` Turning it on<br>`account-second--codes` Your recovery codes |
| **Choose where to go** `account-pick` | `/account/workspaces` | 10 | `account-pick` as it opens |
| **Create an account** `account-signup` | `/account/create` | 10 | `account-signup` as it opens<br>`account-signup--error` A field needs fixing<br>`account-signup--invited` You were invited<br>`account-signup--old` Invitation ended |
| **Confirm your email** `account-verify` | `/account/confirm-email` | 10 | `account-verify` as it opens<br>`account-verify--wrong` It didn’t match |
| **Forgotten password** `account-recover` | `/account/new-password` | 10 | `account-recover` as it opens<br>`account-recover--sent` Link sent<br>`account-recover--new` Choose a new one<br>`account-recover--done` Saved<br>`account-recover--old` Link ended |

## Console

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Password and sign-ins** `account-security` | `/account/security` | 10 | `account-security` as it opens |
| **Home** `console-home` | `/console` | 3 | `console-home` Needs a person<br>`console-home--quiet` Nothing waiting<br>`console-home--partial` One system can’t be read<br>`console-home--first` First day |
| **All actions** `console-actions` | `/console/actions` | 3 | `console-actions` Every action<br>`console-actions--refused` What Decurrent refused<br>`console-actions--loading` Loading<br>`console-actions--empty` Nothing yet |
| **One action** `console-action` | `/console/actions/:actionId` | 2 | `console-action` Verified: happened<br>`console-action--didnot` Verified: did not happen<br>`console-action--shadow` Watched only<br>`console-action--unknown` Sent, result unknown<br>`console-action--refused` Refused<br>`console-action--waiting` Waiting for a yes<br>`console-action--inprogress` In progress<br>`console-action--handedoff` Handed off<br>`console-action--expired` Expired<br>`console-action--answered` Answered |
| **Check an action** `console-check` | `/console/actions/:actionId/check` | 6 | `console-check` Four checks |
| **Approvals** `console-approvals` | `/console/approvals` | 3 | `console-approvals` Waiting<br>`console-approvals--empty` Nothing waiting |
| **One request for a yes** `console-approval` | `/console/approvals/:actionId` | 3 | `console-approval` Waiting for you<br>`console-approval--note` Agent’s note opened<br>`console-approval--changed` It changed while you read<br>`console-approval--own` You’re too close to it<br>`console-approval--yes` You said yes<br>`console-approval--no` You said no |
| **Held** `console-held` | `/console/held` | 3 | `console-held` 13 held<br>`console-held--empty` Nothing held |
| **One held action** `console-held-action` | `/console/held/:actionId` | 3 | `console-held-action` Sent, not known yet<br>`console-held-action--recheck` Re-check now<br>`console-held-action--rechecked` Read again, still not there<br>`console-held-action--record` Record outcome<br>`console-held-action--recorded` Recorded as your word<br>`console-held-action--before` Systems disagree<br>`console-held-action--override` Override it<br>`console-held-action--overridden` Being decided again<br>`console-held-action--refuse` Refuse it<br>`console-held-action--refused` Refused by you |
| **Handoffs** `console-handoffs` | `/console/handoffs` | 3 | `console-handoffs` 7 today<br>`console-handoffs--empty` Nothing handed off |
| **One handoff** `console-handoff` | `/console/handoffs/:actionId` | 3 | `console-handoff` Not taken yet<br>`console-handoff--opened` Taken |
| **Agents** `console-agents` | `/console/agents` | 5 | `console-agents` Workforce<br>`console-agents--empty` None yet<br>`console-agents--denied` Not yours to see<br>`console-agents--loading` Loading<br>`console-agents--stale` Out of date<br>`console-agents--personal` Personal<br>`console-agents--shared` Shared |
| **One agent** `console-agent` | `/console/agents/:agentId` | 5 | `console-agent` Overview<br>`console-agent--power` Effective authority<br>`console-agent--alone` Can it act alone?<br>`console-agent--manage` Manage<br>`console-agent--suspended` Suspended<br>`console-agent--handover` Changing owner |
| **One personal agent** `console-agent-personal` | `/console/agents/personal/:agentId` | 5 | `console-agent-personal` as it opens |
| **One shared agent** `console-agent-shared` | `/console/agents/shared/:agentId` | 5 | `console-agent-shared` Ready to ask<br>`console-agent-shared--blocked` Not ready |
| **Register an agent** `console-register` | `/console/agents/register` | 5 | `console-register` as it opens |
| **Publishers** `console-publishers` | `/console/publishers` | 5 | `console-publishers` as it opens |
| **One publisher** `console-publisher` | `/console/publishers/:publisherId` | 5 | `console-publisher` Approved<br>`console-publisher--block` Block it |
| **What may connect** `console-allowed` | `/console/agents/allowed` | 5 | `console-allowed` as it opens |
| **Policy** `console-policy` | `/console/policy` | 5 | `console-policy` as it opens<br>`console-policy--empty` None yet |
| **Try a change first** `console-draft` | `/console/policy/draft` | 5 | `console-draft` as it opens |
| **Limits** `console-limits` | `/console/limits` | 5 | `console-limits` Complete<br>`console-limits--incomplete` Two are missing |
| **Readiness** `console-readiness` | `/console/readiness` | 5 | `console-readiness` Not ready<br>`console-readiness--ready` Ready to decide |
| **Operations** `console-catalogue` | `/console/operations` | 5 | `console-catalogue` as it opens |
| **One operation** `console-operation` | `/console/operations/:operationId` | 5 | `console-operation` as it opens |
| **Systems** `console-systems` | `/console/systems` | 6 | `console-systems` as it opens |
| **One system** `console-system` | `/console/systems/:systemId` | 6 | `console-system` Enforced<br>`console-system--around` Someone went around it<br>`console-system--unchecked` Not checked |
| **Health** `console-health` | `/console/health` | 6 | `console-health` All working<br>`console-health--dropped` Asking about everything |
| **Attack this setup** `console-attack` | `/console/systems/attack` | 6 | `console-attack` Before a run<br>`console-attack--results` Results<br>`console-attack--running` Running |
| **Receipts** `console-receipts` | `/console/receipts` | 6 | `console-receipts` as it opens |
| **One receipt** `console-receipt` | `/console/receipts/:receiptId` | 6 | `console-receipt` Genuine, and it happened<br>`console-receipt--not` It did not happen<br>`console-receipt--noproof` Proves nothing happened yet<br>`console-receipt--altered` Someone changed it |
| **Export** `console-export` | `/console/export` | 6 | `console-export` Choose what<br>`console-export--ready` Ready |
| **Evidence pack** `console-pack` | `/console/evidence-pack` | 6 | `console-pack` as it opens |
| **Safety and usefulness** `console-measures` | `/console/measures` | 6 | `console-measures` as it opens |
| **Scorecard** `console-scorecard` | `/console/scorecard` | 6 | `console-scorecard` as it opens |
| **People and roles** `console-settings` | `/console/settings/people` | 6 | `console-settings` Everyone<br>`console-settings--role` Change a role |
| **Setup** `console-setup` | `/console/settings/setup` | 6 | `console-setup` Connect a system<br>`console-setup--failed` A check failed<br>`console-setup--done` All done |
| **Retention and time** `console-retention` | `/console/settings/retention` | 6 | `console-retention` as it opens |
| **Console log** `console-log` | `/console/settings/console-log` | 6 | `console-log` as it opens |
| **Support access** `console-access` | `/console/settings/support-access` | 6 | `console-access` Nobody has access<br>`console-access--grant` Let someone in<br>`console-access--live` Someone is looking |
| **Stop everything** `console-stop` | `/console/stop` | 4 | `console-stop` Ready to stop<br>`console-stop--count` Numbers not in yet<br>`console-stop--one` Stop one thing<br>`console-stop--finishing` Finishing<br>`console-stop--settled` Settled (1 held)<br>`console-stop--paused` All settled<br>`console-stop--notdelivered` It hasn’t reached every part<br>`console-stop--unread` Can’t be read |
| **Start again** `console-lift` | `/console/stop/lift` | 4 | `console-lift` Start again<br>`console-lift--norole` You can’t start them |
| **Sign in again** `console-reauth` | `/console/sign-in-again` | 4 | `console-reauth` To publish a policy<br>`console-reauth--approve` To say yes<br>`console-reauth--export` To export<br>`console-reauth--support` To let support in<br>`console-reauth--lift` To start again<br>`console-reauth--done` Done<br>`console-reauth--failed` It didn’t work |
| **Search** `console-search` | `/console/search` | 4 | `console-search` Results<br>`console-search--none` Nothing found<br>`console-search--keys` Shortcuts |
| **You** `console-you` | `/console/you` | 4 | `console-you` as it opens |
| **Nothing here** `console-noaccess` | `/console/nothing-here` | 4 | `console-noaccess` as it opens |

## Emergency stop

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Emergency stop** `login-stop` | `/emergency-stop` | 4 | `login-stop` as it opens<br>`login-stop--done` Stopped<br>`login-stop--notdelivered` It hasn’t arrived |

## Principal’s page

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Home** `person-home` | `/me` | 7 | `person-home` One thing waiting<br>`person-home--quiet` Nothing waiting<br>`person-home--down` Unavailable |
| **Requests** `person-requests` | `/me/requests` | 7 | `person-requests` Waiting for you<br>`person-requests--progress` In progress<br>`person-requests--done` Done<br>`person-requests--notdone` Not done<br>`person-requests--quiet` Nothing waiting<br>`person-requests--down` Unavailable |
| **A request for your yes** `person-confirm` | `/me/requests/:requestId` | 7 | `person-confirm` Asked<br>`person-confirm--twice` Unusual for you<br>`person-confirm--strong` Sign in again first<br>`person-confirm--changed` It changed<br>`person-confirm--old` Out of date<br>`person-confirm--answered` Already answered<br>`person-confirm--notyours` Nothing here<br>`person-confirm--access` As a system’s owner<br>`person-confirm--held` Waiting for something else<br>`person-confirm--refused` Refused<br>`person-confirm--someone` For someone else<br>`person-confirm--which` Which one did you mean? |
| **After you answer** `person-after` | `/me/requests/:requestId/after` | 7 | `person-after` On its way<br>`person-after--slow` Taking longer<br>`person-after--done` Done<br>`person-after--notdone` It didn’t happen<br>`person-after--notsent` Not sent<br>`person-after--no` You said no |
| **Activity** `person-activity` | `/me/activity` | 7 | `person-activity` Everything<br>`person-activity--empty` Nothing yet |
| **A receipt** `person-receipt` | `/me/activity/:receiptId` | 7 | `person-receipt` It happened<br>`person-receipt--not` It didn’t happen<br>`person-receipt--refused` Refused |
| **Connected agents** `person-agents` | `/me/agents` | 7 | `person-agents` Two connected<br>`person-agents--paused` One paused<br>`person-agents--stopped` Stopped by Halden |
| **Connect an agent** `person-connect` | `/me/agents/connect` | 7 | `person-connect` Choose what it may do<br>`person-connect--done` Connected<br>`person-connect--unreviewed` Publisher not reviewed |
| **Permissions** `person-permissions` | `/me/permissions` | 7 | `person-permissions` What you’ve allowed<br>`person-permissions--alone` One may act without asking<br>`person-permissions--empty` Nothing given<br>`person-permissions--withdrawn` One withdrawn |
| **Act without asking?** `person-alone` | `/me/permissions/act-without-asking` | 7 | `person-alone` as it opens |
| **Profile and security** `person-settings` | `/me/settings` | 7 | `person-settings` Your details<br>`person-settings--signedout` Signed out elsewhere |
| **This wasn’t me** `person-report` | `/me/settings/this-wasnt-me` | 7 | `person-report` Tell Halden<br>`person-report--sent` Sent |

## Sandbox

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Your sandbox** `sandbox-home` | `/sandbox` | 8 | `sandbox-home` In use<br>`sandbox-home--done` First change proven<br>`sandbox-home--reset` Starting over<br>`sandbox-home--down` Not answering |
| **Run an action** `sandbox-run` | `/sandbox/run` | 8 | `sandbox-run` The answer is lost<br>`sandbox-run--done` It happened<br>`sandbox-run--refused` Refused<br>`sandbox-run--hold` Held, systems disagree<br>`sandbox-run--handoff` Handed off<br>`sandbox-run--personal` A personal agent<br>`sandbox-run--shared` A shared agent<br>`sandbox-run--swapped` The person changed |
| **Scenarios** `sandbox-scenarios` | `/sandbox/scenarios` | 8 | `sandbox-scenarios` Before a run<br>`sandbox-scenarios--results` Results |
| **Break it** `sandbox-break` | `/sandbox/break-it` | 8 | `sandbox-break` Before a run<br>`sandbox-break--running` Running<br>`sandbox-break--results` Results |
| **Requests** `sandbox-logs` | `/sandbox/requests` | 8 | `sandbox-logs` Every request<br>`sandbox-logs--empty` None yet |
| **One request, in full** `sandbox-record` | `/sandbox/requests/:requestId` | 8 | `sandbox-record` as it opens |
| **Keys** `sandbox-keys` | `/sandbox/keys` | 8 | `sandbox-keys` Your keys<br>`sandbox-keys--made` Just registered |

## Developer portal

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Docs home** `docs-home` | `/docs` | 9 | `docs-home` as it opens |
| **First proven change** `docs-quickstart` | `/docs/first-proven-change` | 9 | `docs-quickstart` as it opens |
| **One action, end to end** `docs-concept` | `/docs/one-action-end-to-end` | 9 | `docs-concept` as it opens |
| **When the answer is lost** `docs-unknown` | `/docs/when-the-answer-is-lost` | 9 | `docs-unknown` as it opens |
| **Handle every ending** `docs-recipe` | `/docs/handle-every-ending` | 9 | `docs-recipe` as it opens |
| **Connectors** `docs-connector` | `/docs/connectors` | 9 | `docs-connector` as it opens |
| **Operation contracts** `docs-contract` | `/docs/operation-contracts` | 9 | `docs-contract` as it opens |
| **What your system can do** `docs-matrix` | `/docs/what-your-system-can-do` | 9 | `docs-matrix` as it opens |
| **Field mappings** `docs-mappings` | `/docs/field-mappings` | 9 | `docs-mappings` as it opens |
| **Packs** `docs-packs` | `/docs/packs` | 9 | `docs-packs` as it opens |
| **Releases** `docs-release` | `/docs/releases/:releaseId` | 9 | `docs-release` as it opens |
| **The five calls** `docs-api` | `/docs/five-calls` | 9 | `docs-api` as it opens |
| **Signing a request** `docs-signing` | `/docs/signing-a-request` | 9 | `docs-signing` as it opens |
| **Replies and reasons** `docs-reasons` | `/docs/replies-and-reasons` | 9 | `docs-reasons` as it opens |
| **MCP** `docs-mcp` | `/docs/mcp` | 9 | `docs-mcp` as it opens |
| **Schemas** `docs-schemas` | `/docs/schemas` | 9 | `docs-schemas` as it opens |
| **Request debugger** `docs-debugger` | `/docs/request-debugger` | 9 | `docs-debugger` as it opens |
| **Sign-in check** `docs-signin` | `/docs/sign-in-check` | 9 | `docs-signin` as it opens |
| **Receipts** `docs-verify` | `/docs/receipts` | 9 | `docs-verify` as it opens |
| **Changelog** `docs-changelog` | `/docs/changelog` | 9 | `docs-changelog` as it opens |
| **Three kinds of test** `docs-test` | `/docs/three-kinds-of-test` | 9 | `docs-test` as it opens |
| **Readiness** `docs-readiness` | `/docs/readiness` | 9 | `docs-readiness` as it opens |
| **Connector qualification** `docs-qualify` | `/docs/connector-qualification` | 9 | `docs-qualify` as it opens |
| **Search the docs** `docs-search` | `/docs/search` | 9 | `docs-search` Results<br>`docs-search--none` Not there yet |

## Messages, and pages anyone can open

| Screen | Address | Piece | States |
| --- | --- | --- | --- |
| **Message: a sign-in code** `mail-code` | `/messages/code` | 11 | `mail-code` as it opens |
| **Message: something changed** `mail-done` | `/messages/something-changed` | 11 | `mail-done` as it opens |
| **Message: an invitation** `mail-invite` | `/messages/invitation` | 11 | `mail-invite` as it opens |
| **Message: an agent needs an owner** `mail-owner` | `/messages/needs-an-owner` | 11 | `mail-owner` as it opens |
| **Message: a new password** `mail-password` | `/messages/new-password` | 11 | `mail-password` as it opens |
| **Message: everything was stopped** `mail-stop` | `/messages/stopped` | 11 | `mail-stop` as it opens |
| **Message: something needs you** `mail-yes` | `/messages/something-needs-you` | 11 | `mail-yes` as it opens |
| **An evidence pack, opened by anyone** `pack-open` | `/open/evidence-packs/:packId` | 11 | `pack-open` as it opens |
| **Something broke on our side** `page-error` | `/something-broke` | 11 | `page-error` as it opens |
| **Nothing at this address** `page-notfound` | `/not-found` | 11 | `page-notfound` as it opens |
| **You’ve been signed out** `page-signedout` | `/signed-out` | 11 | `page-signedout` as it opens |
| **Emergency stop is somewhere else** `page-stop-address` | `/where-is-the-stop` | 11 | `page-stop-address` as it opens |
| **A receipt, opened by anyone** `receipt-open` | `/open/receipts/:receiptId` | 11 | `receipt-open` Everything holds<br>`receipt-open--partial` Only part of it |
