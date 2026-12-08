package ui

import (
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// pageTemplate renders the workspace. Zero JavaScript: disclosures
// and the project switcher are native details/summary elements,
// keyboard-operable by default. Visual system adapted from the
// prompt80 Studio2 prototype: narrow column, warm neutrals, serif
// display, forest-green accent.
var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{
	"pathescape": url.PathEscape,
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Studio — {{.Project.Name}}</title>
<style>
:root{
  --bg:#faf8f4; --surface:#ffffff; --surface-2:#f4f0e8; --surface-3:#eeeadf;
  --line:#e8e3d8; --line-strong:#d4cdbf;
  --ink:#1a1917; --ink-2:#4a4842; --muted:#6b6a66; --dim:#a8a49b;
  --accent:#2f4a3a; --green:#3f7a5a; --amber:#b27a2f; --red:#b0413e;
  --serif:'Iowan Old Style','Charter','Palatino Linotype',Georgia,serif;
  --sans:-apple-system,BlinkMacSystemFont,'Inter','Segoe UI',Roboto,sans-serif;
  --mono:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;
}
*{box-sizing:border-box;margin:0;padding:0}
body{background:var(--bg);color:var(--ink);font-family:var(--sans);font-size:15px;line-height:1.55;-webkit-font-smoothing:antialiased}
.shell{max-width:780px;margin:0 auto;padding:0 24px;min-height:100dvh;display:flex;flex-direction:column}
.chrome{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:18px 0 14px;position:sticky;top:0;background:var(--bg);z-index:20;border-bottom:1px solid var(--line)}
.brand{font-family:var(--serif);font-size:20px;font-weight:500;letter-spacing:-.02em}
details.switch{position:relative}
details.switch summary{list-style:none;cursor:pointer;padding:4px 10px;border-radius:8px;font-size:14px}
details.switch summary:hover{background:var(--surface-2)}
details.switch summary::-webkit-details-marker{display:none}
details.switch summary .chev{color:var(--dim);font-size:11px}
.switch-list{position:absolute;top:calc(100% + 6px);left:0;background:var(--surface);border:1px solid var(--line);border-radius:10px;padding:6px;min-width:240px;box-shadow:0 4px 20px rgba(0,0,0,.08);z-index:30}
.switch-list a{display:block;padding:8px 12px;border-radius:6px;text-decoration:none;color:var(--ink);font-size:13.5px;font-weight:500}
.switch-list a:hover{background:var(--surface-2)}
.switch-list a small{display:block;font-weight:400;color:var(--muted);font-size:11.5px}
.status{font-size:13px;color:var(--muted);display:flex;align-items:center;gap:6px}
.dot{width:6px;height:6px;border-radius:50%;background:var(--green)}
.strip{display:flex;gap:6px;flex-wrap:wrap;margin:26px 0 8px}
.ms{flex:1 1 90px;background:var(--surface);border:1px solid var(--line);border-radius:10px;padding:9px 11px;font-size:12px}
.ms b{display:block;font-size:11px;letter-spacing:.06em;color:var(--ink-2)}
.ms .lbl{font-weight:600;text-transform:uppercase;font-size:10.5px;letter-spacing:.06em}
.ms .lbl.passed{color:var(--green)} .ms .lbl.blocked{color:var(--red)} .ms .lbl.incomplete{color:var(--amber)} .ms .lbl.unverified{color:var(--dim)}
.ms small{color:var(--muted);display:block;margin-top:2px;line-height:1.4}
.ms .ts{font-family:var(--mono);font-size:10.5px}
.ms-ev{margin-top:6px}
.ms-ev summary{font-size:11px;color:var(--muted);cursor:pointer}
.ms-ev summary:hover{color:var(--ink)}
.ms-ev .ms-line{font-size:11px;color:var(--muted);margin-top:2px}
.ms-ev .ms-line b{display:inline;font-size:11px;letter-spacing:0}
.baseline{font-size:11.5px;color:var(--dim);margin:2px 0 26px}
.scope{font-size:12px;color:var(--muted);margin:0 0 26px}
.group{margin-bottom:38px}
.group-head{display:flex;align-items:baseline;gap:10px;margin-bottom:14px;padding-bottom:10px;border-bottom:1px solid var(--line)}
.group-title{font-size:11.5px;font-weight:600;letter-spacing:.1em;text-transform:uppercase;color:var(--ink-2)}
.group-count{font-size:11.5px;color:var(--muted);font-variant-numeric:tabular-nums;font-weight:500}
.group-hint{font-size:12px;color:var(--muted);margin-left:auto;font-style:italic}
.group-empty{font-size:13.5px;color:var(--dim);padding:14px 2px;font-style:italic}
.decision{background:var(--surface);border:1px solid var(--line);border-radius:14px;padding:20px 22px;margin-bottom:12px}
.decision-title{font-size:16.5px;font-weight:600;letter-spacing:-.012em;margin-bottom:4px}
.decision-meta{font-size:13.5px;color:var(--ink-2);margin-bottom:12px}
.btn{display:inline-block;font-size:14px;font-weight:500;padding:9px 18px;border-radius:9px;background:var(--accent);color:#fff;text-decoration:none}
.btn:hover{background:#243c2e}
details.ev{margin-top:14px}
details.ev summary{cursor:pointer;color:var(--muted);font-size:13.5px}
details.ev summary:hover{color:var(--ink)}
.ev-row{display:flex;gap:16px;padding:6px 0;font-size:13px;border-top:1px solid var(--line)}
.ev-row:first-of-type{margin-top:10px}
.ev-label{color:var(--muted);flex:0 0 110px;font-size:12px;font-weight:500}
.ev-value{color:var(--ink-2);flex:1;word-break:break-word}
.quiet{background:var(--surface);border:1px solid var(--line);border-radius:12px;overflow:hidden}
.quiet-item{border-bottom:1px solid var(--line)}
.quiet-item:last-child{border-bottom:none}
.quiet-row{display:flex;justify-content:space-between;align-items:center;padding:14px 20px 6px;font-size:14px;gap:14px}
.row-ev{padding:0 20px 12px}
.row-ev summary{font-size:12.5px}
.receipt-ev{margin:0 0 10px 82px}
.receipt-ev summary{font-size:12.5px}
.qw{display:flex;align-items:center;gap:11px;color:var(--ink-2);min-width:0}
.qw .dot{flex-shrink:0}
.qw .t{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.qs{color:var(--muted);font-size:12.5px;font-variant-numeric:tabular-nums;flex-shrink:0;text-align:right}
.receipt{display:flex;align-items:baseline;gap:16px;padding:11px 2px;font-size:14px;color:var(--ink-2)}
.receipt-time{font-size:12.5px;color:var(--dim);font-variant-numeric:tabular-nums;flex:0 0 66px;font-family:var(--mono)}
.receipt-what{flex:1;line-height:1.5}
.receipt-what strong{font-weight:500;color:var(--ink)}
.badge{font-size:10.5px;font-weight:600;letter-spacing:.06em;text-transform:uppercase;padding:2px 8px;border-radius:4px;margin-left:8px;white-space:nowrap}
.badge.failed,.badge.denied{background:#f6e4e3;color:var(--red)}
.badge.expired,.badge.superseded{background:#f8eeda;color:var(--amber)}
.composer{margin:8px 0 40px;background:var(--surface);border:1px solid var(--line-strong);border-radius:12px;padding:14px 18px;color:var(--dim);font-size:14px}
.composer b{color:var(--muted);font-weight:500}
.composer textarea{width:100%;margin:10px 0 12px;padding:10px 12px;border:1px solid var(--line-strong);border-radius:9px;font:inherit;font-size:14px;color:var(--ink);background:var(--bg);resize:vertical}
.composer button.btn{border:0;cursor:pointer;font-family:inherit}
.composer-note{font-size:12px;color:var(--dim);margin-top:10px}
.foot{margin-top:auto;padding:22px 0;color:var(--dim);font-size:12px;border-top:1px solid var(--line)}
@media(max-width:640px){.shell{padding:0 16px}.ev-row{flex-direction:column;gap:2px}.ev-label{flex:none}.receipt-time{flex-basis:58px}.receipt-ev{margin-left:0}}
@media(prefers-reduced-motion:reduce){*{animation:none!important;transition:none!important}}
</style>
</head>
<body>
<div class="shell">
  <header class="chrome">
    <div style="display:flex;align-items:center;gap:2px">
      <div class="brand">Studio</div>
      <details class="switch">
        <summary>{{.Project.Name}} <span class="chev">▾</span></summary>
        <div class="switch-list">
          {{range .Projects}}<a href="/p/{{.ID | pathescape}}">{{.Name}}<small>{{.ID}}</small></a>{{end}}
        </div>
      </details>
    </div>
    <div class="status"><span class="dot"></span>Ready</div>
  </header>

  <main>
    <section aria-label="Milestones">
      <div class="strip">
        {{range .Milestones}}<div class="ms"><b>{{.ID}} — {{.Name}}</b><span class="lbl {{.State}}">{{.State}}</span><small>{{.Summary}}</small>
          {{if .At}}<small class="ts">{{.At.UTC.Format "2006-01-02 15:04"}} UTC</small>{{else}}<small class="ts">checked {{$.RenderedAt}}</small>{{end}}
          <details class="ms-ev"><summary>Evidence</summary>
            <div class="ms-line">{{.Scope}}</div>
            {{range .Lines}}<div class="ms-line"><b>{{.Label}}:</b> {{.Value}}</div>{{end}}
          </details>
        </div>{{end}}
      </div>
    </section>
    <p class="scope">Project scope: SOS records for this project only — apps, builds, deployments and runs have no project mapping and are not shown here.</p>

    <section class="group" aria-label="Needs you">
      <div class="group-head"><span class="group-title">Needs you</span><span class="group-count">{{len .Page.NeedsYou}}</span><span class="group-hint">nothing else needs your attention</span></div>
      {{if .Page.NeedsYou}}{{range .Page.NeedsYou}}
      <article class="decision">
        <div class="decision-title">{{.Title}}</div>
        <div class="decision-meta">{{.Summary}}</div>
        {{range .Actions}}<a class="btn" href="{{.URL}}">{{.Label}} →</a>{{end}}
        <details class="ev"><summary>See details</summary>
          {{range .Evidence}}<div class="ev-row"><div class="ev-label">{{.Label}}</div><div class="ev-value">{{.Value}}</div></div>{{end}}
          <div class="ev-row"><div class="ev-label">Source</div><div class="ev-value" style="font-family:var(--mono);font-size:12px">{{.Reference.Table}}:{{.Reference.ID}}</div></div>
        </details>
      </article>
      {{end}}{{else}}<div class="group-empty">All clear — nothing needs your attention.</div>{{end}}
    </section>

    <section class="group" aria-label="Running quietly">
      <div class="group-head"><span class="group-title">Running quietly</span><span class="group-hint">no action needed</span></div>
      {{if .Page.Running}}<div class="quiet">{{range .Page.Running}}
        <div class="quiet-item">
          <div class="quiet-row"><div class="qw"><span class="dot"></span><span class="t">{{.Title}}</span></div><div class="qs">{{.Status}}</div></div>
          <details class="ev row-ev"><summary>Details</summary>
            {{range .Evidence}}<div class="ev-row"><div class="ev-label">{{.Label}}</div><div class="ev-value">{{.Value}}</div></div>{{end}}
            <div class="ev-row"><div class="ev-label">Source</div><div class="ev-value" style="font-family:var(--mono);font-size:12px">{{.Reference.Table}}:{{.Reference.ID}}</div></div>
          </details>
        </div>
      {{end}}</div>{{else}}<div class="group-empty">Nothing running right now.</div>{{end}}
    </section>

    <section class="group" aria-label="Done today">
      <div class="group-head"><span class="group-title">Done today</span><span class="group-count">{{len .Page.Done}}</span><span class="group-hint">UTC day · every action receipted</span></div>
      {{if .Page.Done}}{{range .Page.Done}}
      <div class="receipt"><div class="receipt-time">{{.CompletedAt.UTC.Format "3:04pm"}}</div><div class="receipt-what"><strong>{{.Title}}</strong> · {{.Summary}}{{if ne .Status "approved"}}{{if ne .Status "passed"}}<span class="badge {{.Status}}">{{.Status}}</span>{{end}}{{end}}</div></div>
      <details class="ev receipt-ev"><summary>Details</summary>
        {{range .Evidence}}<div class="ev-row"><div class="ev-label">{{.Label}}</div><div class="ev-value">{{.Value}}</div></div>{{end}}
        <div class="ev-row"><div class="ev-label">Source</div><div class="ev-value" style="font-family:var(--mono);font-size:12px">{{.Reference.Table}}:{{.Reference.ID}}</div></div>
      </details>
      {{end}}{{else}}<div class="group-empty">Nothing completed today yet.</div>{{end}}
    </section>

    <form class="composer" method="post" action="/p/{{.Project.ID | pathescape}}/intake" aria-label="Instruction composer">
      <label for="instruction"><b>Ask or tell Studio anything…</b></label>
      <textarea id="instruction" name="instruction" rows="3" maxlength="32768" required placeholder="Describe the outcome you want in this project"></textarea>
      <input type="hidden" name="csrf" value="{{.Page.Composer.CSRF}}">
      <input type="hidden" name="key" value="{{.Page.Composer.Key}}">
      <div><button class="btn" type="submit">Send instruction</button></div>
      <div class="composer-note">Submits a project-scoped intent to Studio. The new intent appears under Running quietly once Studio confirms.</div>
    </form>
  </main>
  <footer class="foot">Project workspace · data rendered {{.RenderedAt}} · project {{.Project.ID}}</footer>
</div>
</body>
</html>`))

// pageView is the template root.
type pageView struct {
	Page       PageData
	Project    Project
	Projects   []Project
	Milestones []MilestoneGate
	RenderedAt string
}

func writePage(w http.ResponseWriter, page PageData, milestones []MilestoneGate) {
	// Buffer first: a render failure answers 503 instead of a
	// truncated 200.
	html, err := renderPage(page, milestones)
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, html)
}

// renderPage renders the workspace to a string (pure; unit-tested).
func renderPage(page PageData, milestones []MilestoneGate) (string, error) {
	var sb strings.Builder
	err := pageTemplate.Execute(&sb, pageView{
		Page: page, Project: page.Project, Projects: page.Projects,
		Milestones: milestones,
		RenderedAt: page.RenderLabel(),
	})
	return sb.String(), err
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>401 — No operator session</h1>` +
		`<p>Run <code>task ui:session-mint</code> from miniapp-studio-ui, then reload. ` +
		`This page cannot mint sessions: operator session issuance (F1) stays an open decision.</p></body></html>`))
}

func writeForbidden(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>403 — Unknown project</h1>` +
		`<p>This project is not in your workspace.</p></body></html>`))
}

func writeUnavailable(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>503 — Studio data unavailable</h1><p>The workspace could not load its data.</p></body></html>`))
}

func writeBadRequest(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>400 — Bad request</h1><p>` + template.HTMLEscapeString(msg) + `</p></body></html>`))
}

func writeCSRFRefused(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>403 — Form expired or forged</h1>` +
		`<p>Reload the project page and resend. Nothing was submitted.</p></body></html>`))
}

// writeIntakeAccepted renders the acceptance document from a 200
// Studio receipt. It is the only success the composer can show.
func writeIntakeAccepted(w http.ResponseWriter, p Project, rec intakeReceipt) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	dup := ""
	if rec.Duplicate {
		dup = `<p><b>Already recorded</b> — this reference converges on the original submission; no duplicate work was created.</p>`
	}
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>Instruction accepted</h1>` +
		`<p>Studio confirmed durable intake for project <b>` + template.HTMLEscapeString(p.Name) + `</b>.</p>` +
		`<p style="font-family:monospace">intent ` + template.HTMLEscapeString(rec.IntentID) +
		`<br>digest ` + template.HTMLEscapeString(rec.Digest) +
		`<br>state ` + template.HTMLEscapeString(rec.State) + `</p>` + dup +
		`<p>The new intent appears under Running quietly. <a href="/p/` + url.PathEscape(p.ID) + `">Back to the project</a>.</p></body></html>`))
}

// writeIntakeUnconfirmed renders every non-accepted outcome: the
// honest problem copy plus an editable retry form carrying the same
// idempotency key, so resubmission converges instead of duplicating.
func writeIntakeUnconfirmed(w http.ResponseWriter, p Project, csrf, key, instruction, problem string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>Instruction not accepted</h1>` +
		`<p>` + template.HTMLEscapeString(problem) + `</p>` +
		`<form method="post" action="/p/` + url.PathEscape(p.ID) + `/intake">` +
		`<p><textarea name="instruction" rows="4" cols="60" maxlength="32768" required>` +
		template.HTMLEscapeString(instruction) + `</textarea></p>` +
		`<input type="hidden" name="csrf" value="` + template.HTMLEscapeString(csrf) + `">` +
		`<input type="hidden" name="key" value="` + template.HTMLEscapeString(key) + `">` +
		`<p><button type="submit">Resend with the same reference</button></p></form>` +
		`<p><a href="/p/` + url.PathEscape(p.ID) + `">Back to the project</a>.</p></body></html>`))
}

func writeEmpty(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;max-width:40em;margin:4em auto">` +
		`<h1>Studio</h1><p>` + template.HTMLEscapeString(msg) + `</p></body></html>`))
}
