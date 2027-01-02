package pages

import (
	"html/template"

	"github.com/Noemai-org/noema/services/core/personpage/assets"
)

// The pages draw the shared layer's Brand part in its frame, with its tokens and parts stylesheets and the person copy files; they hold no colour, size or sentence of their own (design v3.3 11A, 11B).
// Every word is a copy key, `t "key"`; a missing key is an error.
var texts = assets.Copy()

const layout = `{{define "top"}}<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} · {{.Name}}</title>{{.Head}}</head><body><div class="ds-frame" data-surface="person"><header class="ds-header">{{.BrandHTML}}</header><main class="ds-main">{{end}}
{{define "bottom"}}</main></div></body></html>{{end}}
{{define "consent"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1>
{{if .ShowAgent}}<p>{{t "connect.consent.agent" "agent" .Agent "enterprise" .Enterprise}}</p>{{else}}<p>{{t "connect.consent.agent_unknown" "enterprise" .Enterprise}}</p>{{end}}
<p class="ds-faded">{{t "connect.consent.note"}}</p>
<form method="post" action="/connect/consent"><input type="hidden" name="token" value="{{.Token}}">
<fieldset class="ds-fieldset"><legend class="ds-label">{{t "connect.consent.look"}}</legend>{{range .Offer.Look}}<label class="ds-choice"><input type="checkbox" name="look" value="{{.}}"> {{scope .}}</label>{{else}}<p class="ds-faded">{{t "connect.consent.nothing_offered"}}</p>{{end}}</fieldset>
<fieldset class="ds-fieldset"><legend class="ds-label">{{t "connect.consent.change"}}</legend>{{range .Offer.Change}}<label class="ds-choice"><input type="checkbox" name="change" value="{{.}}"> {{scope .}}</label>{{else}}<p class="ds-faded">{{t "connect.consent.nothing_offered"}}</p>{{end}}</fieldset>
<fieldset class="ds-fieldset"><legend class="ds-label">{{t "connect.consent.sensitive"}}</legend>{{range .Offer.Sensitive}}<label class="ds-choice"><input type="checkbox" name="sensitive" value="{{.}}"> {{scope .}}</label>{{else}}<p class="ds-faded">{{t "connect.consent.nothing_offered"}}</p>{{end}}</fieldset>
<p><button class="ds-button ds-button-primary" type="submit" name="decision" value="connect">{{t "connect.consent.connect"}}</button> <button class="ds-button" type="submit" name="decision" value="decline">{{t "connect.consent.decline"}}</button></p></form>{{template "bottom" .}}{{end}}
{{define "failure"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1><p>{{.Message}}</p><ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>{{if .Reference}}<p class="ds-faded">{{t "connect.frame.reference"}} {{.Reference}}</p>{{end}}{{template "bottom" .}}{{end}}
{{define "done"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1><p>{{.Message}}</p>{{if .Steps}}<ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>{{end}}{{if .Link}}<p><a class="ds-button" href="{{.Link}}">{{.LinkText}}</a></p>{{end}}{{template "bottom" .}}{{end}}
{{define "invitation"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1><p>{{.Enterprise}}</p>{{if .Message}}<p>{{.Message}}</p>{{end}}{{if .Link}}<p><a class="ds-button ds-button-primary" href="{{.Link}}">{{.LinkText}}</a></p>{{end}}{{template "bottom" .}}{{end}}
{{define "card"}}<div class="ds-part"><strong>{{.Agent}}</strong> {{t "connect.agents.card.from"}} {{.Publisher}}<br>{{.State}}
{{if .Look}}<p>{{t "connect.agents.card.look"}} {{range .Look}}{{scope .}}. {{end}}</p>{{end}}{{if .Change}}<p>{{t "connect.agents.card.change"}} {{range .Change}}{{scope .}}. {{end}}</p>{{end}}
{{if .Restrictions}}<p class="ds-faded">{{t "connect.agents.card.limits"}} {{range .Restrictions}}{{.}} {{end}}</p>{{end}}</div>{{end}}
{{define "agents"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1>
{{range .Cards}}{{template "card" .}}<form method="post" action="/me/agents/act"><input type="hidden" name="ref" value="{{.Ref}}"><p><button class="ds-button" type="submit" name="action" value="pause">{{t "connect.action.pause"}}</button> <button class="ds-button" type="submit" name="action" value="always_ask">{{t "connect.action.always_ask"}}</button></p></form>{{else}}<p>{{t "connect.agents.empty"}}</p>{{end}}
{{if .Operator}}<h2 class="ds-section-title">{{t "connect.agents.operator_title"}}</h2>{{range .OperatorCards}}{{template "card" .}}{{end}}{{end}}{{template "bottom" .}}{{end}}`

// pageTemplate is parsed once for each handler, because the words of a scope come from that handler's ports.
func pageTemplate(words func(string) (string, bool)) (*template.Template, error) {
	scope := func(id string) string {
		if words != nil {
			if v, ok := words(id); ok && v != "" {
				return v
			}
		}
		if v, ok := texts.Lookup("scope." + id); ok {
			return v
		}
		return texts.T("connect.scope.other")
	}
	return template.New("pages").Funcs(template.FuncMap{"t": texts.T, "scope": scope}).Parse(layout + activityLayout)
}
