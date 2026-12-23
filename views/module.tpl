<a class="back" href="/">All modules</a>
<h1><b class="code">{{.M.Code}}</b> {{.M.Title}}</h1>
<p class="lead">{{.M.Summary}}</p>

<section class="box"><h2>Test</h2>
<p>{{.QCount}} questions. Pass mark 75%. Free.</p>
{{if .Uid}}{{if .QCount}}
<a class="btn" href="/test/{{.M.Id}}?start=1">Take the full test ({{.FullCount}} questions)</a>{{with index .Saved ""}}<em class="badge">In progress {{.Done}}/{{.Total}}</em>{{end}}
<p><small>The full test is timed: 75 seconds per question, like the real exam.</small></p>
{{if ne .FullCount .QCount}}<p><small>The full test has {{.FullCount}} questions, the same length as the real exam, picked at random from a bank of {{.QCount}} and spread across the sub-modules in line with the syllabus. Every attempt is different.</small></p>{{end}}
{{if .Topics}}<h3>Or practise a sub-module</h3>
<ul class="subs">{{range .Topics}}{{$k := .Key}}<li>
<a href="/test/{{$.M.Id}}?start=1&topic={{$k}}"><span>{{.Label}}</span>{{with index $.Saved $k}}<em class="badge">In progress {{.Done}}/{{.Total}}</em>{{end}}<small>{{if ne .Take .Count}}{{.Take}} of {{.Count}}{{else}}{{.Count}}{{end}} questions</small></a></li>{{end}}</ul>{{end}}
{{else}}<p>Questions for this module are being added.</p>{{end}}{{else}}<a class="btn" href="/login">Log in to take the test</a>{{end}}
{{if .Attempts}}<h3>Your recent attempts</h3><ul class="att">{{range .Attempts}}<li>{{.Score}} of {{.Total}}<span>{{.Created.Format "2 Jan 2006"}}</span></li>{{end}}</ul>{{end}}
</section>

<section class="box"><h2>References</h2>
{{if not .Refs}}<p>References for this module are being prepared.</p>
{{else if .Owned}}
{{range .Refs}}<details class="ref"><summary>{{.Title}}</summary>
<p><a href="/ref/{{$.M.Id}}?f={{.File}}" target="_blank" rel="noopener">Open in a new tab</a></p>
<iframe class="pdf" src="/ref/{{$.M.Id}}?f={{.File}}" title="{{.Title}}" loading="lazy"></iframe>
</details>{{end}}
{{else}}
<ul class="locked">{{range .Refs}}<li>{{.Title}}</li>{{end}}</ul>
{{if .Uid}}<p>One-off access to all references in this module for KES {{.M.Price}}. You will get an M-Pesa prompt on your phone.</p>
<form method="post" action="/pay/{{.M.Id}}"><label>M-Pesa number<input name="phone" placeholder="0712 345 678" inputmode="tel" required></label><button>Pay KES {{.M.Price}} and unlock</button></form>
{{if .Pending}}<p>A payment is waiting for your PIN. Refresh this page once you have approved it.</p>{{end}}
{{else}}<a class="btn" href="/login">Log in to unlock</a>{{end}}
{{end}}
</section>