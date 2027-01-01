package pages

import "html/template"

// css is the one stylesheet: calm, one type scale, colour only for state. It is served by the handler itself (style-src 'self'); no page carries an inline style or a script.
const css = `body{font:16px/1.5 system-ui,sans-serif;margin:0;color:#1a1a1a;background:#fff}
main{max-width:34rem;margin:0 auto;padding:1.5rem}
header{border-bottom:1px solid #ddd;padding:1rem 1.5rem;font-weight:600}
h1{font-size:1.5rem;margin:0 0 1rem}
fieldset{border:1px solid #ccc;border-radius:.5rem;margin:0 0 1rem;padding:.75rem 1rem}
legend{font-weight:600}
label{display:block;margin:.25rem 0}
.actions{display:flex;gap:1rem;margin-top:1.5rem}
button,.button{flex:1;font:inherit;padding:.9rem 1rem;border:2px solid #1a1a1a;border-radius:.5rem;background:#fff;color:#1a1a1a;cursor:pointer}
.note{color:#444}
.ref{color:#444;font-size:.875rem}
.card{border:1px solid #ccc;border-radius:.5rem;padding:1rem;margin:0 0 1rem}`

const layout = `{{define "top"}}<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title><link rel="stylesheet" href="/connect/page.css"></head><body><header>{{.Brand}}</header><main>{{end}}
{{define "bottom"}}</main></body></html>{{end}}
{{define "consent"}}{{template "top" .}}<h1>{{.Title}}</h1>
{{if .ShowAgent}}<p>{{.Agent}} asks to connect with {{.Enterprise}}.</p>{{else}}<p>An agent asks to connect with {{.Enterprise}}.</p>{{end}}
<p class="note">Nothing is switched on. Choose what it may do. You can change this later.</p>
<form method="post" action="/connect/consent"><input type="hidden" name="token" value="{{.Token}}">
<fieldset><legend>Look at</legend>{{range .Offer.Look}}<label><input type="checkbox" name="look" value="{{.}}"> {{.}}</label>{{else}}<p class="note">Nothing offered.</p>{{end}}</fieldset>
<fieldset><legend>Change, asking you every time</legend>{{range .Offer.Change}}<label><input type="checkbox" name="change" value="{{.}}"> {{.}}</label>{{else}}<p class="note">Nothing offered.</p>{{end}}</fieldset>
<fieldset><legend>Sensitive, always asks, needs a stronger sign-in</legend>{{range .Offer.Sensitive}}<label><input type="checkbox" name="sensitive" value="{{.}}"> {{.}}</label>{{else}}<p class="note">Nothing offered.</p>{{end}}</fieldset>
<div class="actions"><button type="submit" name="decision" value="connect">Connect this agent</button><button type="submit" name="decision" value="decline">Decline</button></div></form>{{template "bottom" .}}{{end}}
{{define "failure"}}{{template "top" .}}<h1>{{.Title}}</h1><p>{{.Message}}</p><ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>{{if .Reference}}<p class="ref">Reference: {{.Reference}}</p>{{end}}{{template "bottom" .}}{{end}}
{{define "done"}}{{template "top" .}}<h1>{{.Title}}</h1><p>{{.Message}}</p>{{if .Steps}}<ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>{{end}}{{if .Link}}<p><a class="button" href="{{.Link}}">{{.LinkText}}</a></p>{{end}}{{template "bottom" .}}{{end}}
{{define "invitation"}}{{template "top" .}}<h1>{{.Title}}</h1><p>{{.Enterprise}}</p>{{if .Message}}<p>{{.Message}}</p>{{end}}{{if .Link}}<p><a class="button" href="{{.Link}}">{{.LinkText}}</a></p>{{end}}{{template "bottom" .}}{{end}}
{{define "card"}}<div class="card"><strong>{{.Agent}}</strong> from {{.Publisher}}<br>{{.State}}
{{if .Look}}<p>Can look at: {{range .Look}}{{.}} {{end}}</p>{{end}}{{if .Change}}<p>Can change, asking you: {{range .Change}}{{.}} {{end}}</p>{{end}}
{{if .Restrictions}}<p class="note">Your organisation's limits: {{range .Restrictions}}{{.}} {{end}}</p>{{end}}</div>{{end}}
{{define "agents"}}{{template "top" .}}<h1>{{.Title}}</h1>
{{range .Cards}}{{template "card" .}}<form method="post" action="/me/agents/act"><input type="hidden" name="ref" value="{{.Ref}}"><div class="actions"><button type="submit" name="action" value="pause">Pause this agent for me</button><button type="submit" name="action" value="always_ask">Always ask me</button></div></form>{{else}}<p>No agent is connected.</p>{{end}}
{{if .Operator}}<h1>Your organisation's agents</h1>{{range .OperatorCards}}{{template "card" .}}{{end}}{{end}}{{template "bottom" .}}{{end}}`

var tpl = template.Must(template.New("pages").Parse(layout))
