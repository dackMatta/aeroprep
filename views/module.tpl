<a class="back" href="/">All modules</a>
<h1><b class="code">{{.M.Code}}</b> {{.M.Title}}</h1>
<p class="lead">{{.M.Summary}}</p>
<section class="box"><h2>Test</h2>
{{if not .Uid}}<a class="btn" href="/login">Log in to take a test</a>
{{else}}
{{if .Free}}<p>Free module: unlimited attempts.</p>{{else if .Unlocked}}<p>Unlocked: unlimited attempts.</p>{{else}}<p>Free: <b>1 full test</b> and <b>3 attempts on each sub-module</b>.</p>{{end}}
{{if .QCount}}
{{$full := index .Saved ""}}
{{if or .Unlocked $full (gt (index .Left "") 0)}}<a class="btn" href="/test/{{.M.Id}}?start=1">Full test ({{.FullCount}} questions)</a>{{with $full}}<em class="badge">In progress {{.Done}}/{{.Total}}</em>{{end}}
{{else}}<p><em class="badge">Free full test used</em></p>{{end}}
{{if .Mistakes}}<p>{{if .Unlocked}}<a class="btn ghost" href="/test/{{.M.Id}}?start=1&topic=mistakes">Practise my mistakes ({{.Mistakes}})</a>{{else}}<small>Unlock to practise your {{.Mistakes}} mistakes.</small>{{end}}</p>{{end}}
{{if .Topics}}<h3>Sub-modules</h3>
<ul class="subs">{{range .Topics}}{{$k := .Key}}{{$s := index $.Saved $k}}{{$n := index $.Left $k}}<li>
{{if or $.Unlocked $s (gt $n 0)}}<a href="/test/{{$.M.Id}}?start=1&topic={{$k}}"><span>{{.Label}}</span>{{with $s}}<em class="badge">In progress {{.Done}}/{{.Total}}</em>{{end}}<small>{{if not $.Unlocked}}{{$n}} of 3 left, {{end}}{{.Take}} questions</small></a>
{{else}}<a href="#unlock"><span>{{.Label}}</span><small>Locked</small></a>{{end}}</li>{{end}}</ul>{{end}}
{{else}}<p>Questions are being added.</p>{{end}}
{{if not .Unlocked}}<div id="unlock"><h3>Unlock this module</h3>
<form method="post" action="/pay/{{.M.Id}}"><label>M-Pesa number<input name="phone" inputmode="tel" placeholder="0712 345 678" required></label><button>Unlock for KES {{.M.Price}}</button></form>
<p><a href="/pass">Or get every module with one pass</a></p>
{{if .Pending}}<p>A payment is waiting for your PIN. Refresh once you have approved it.</p>{{end}}</div>{{end}}
{{if .Attempts}}<h3>Recent attempts</h3><ul class="att">{{range .Attempts}}<li>{{.Score}} of {{.Total}}<span>{{.Created.Format "2 Jan 2006"}}</span></li>{{end}}</ul>{{end}}
{{end}}
</section>
<section class="box"><h2>References</h2>
{{if not .Refs}}<p>References are being prepared.</p>
{{else if .Uid}}{{range .Refs}}<details class="ref"><summary>{{.Title}}</summary><p><a href="/ref/{{$.M.Id}}?f={{.File}}" target="_blank" rel="noopener">Open in a new tab</a></p><iframe class="pdf" src="/ref/{{$.M.Id}}?f={{.File}}" title="{{.Title}}" loading="lazy"></iframe></details>{{end}}
{{else}}<a class="btn" href="/login">Log in to read them</a>{{end}}
</section>