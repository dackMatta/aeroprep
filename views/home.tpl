<div class="intro">
<h1>Revise one Part-66 module at a time.</h1>
<p class="lead">Every module has a free test with a 75% pass mark. Unlock a module’s unlimited tests and sub module tests with a small one-off M-Pesa payment.</p>
</div>
{{if .Uid}}<div class="stats">
<div><b>{{.Passed}}</b><small>modules passed</small></div>
<div><b>{{.Tests}}</b><small>tests taken</small></div>
{{if .Weak}}<div><b>{{.Weak}}</b><small>weakest, {{.Low}}%</small></div>{{end}}
</div>{{if .Continue}}<a class="btn" href="{{.Continue}}">Continue where you left off</a>{{end}}{{end}}
<ul class="mods">
{{range .Modules}}<li><a href="/module/{{.Id}}"><b class="code">{{.Code}}</b>
<span class="t"><strong>{{.Title}}</strong><small>{{.Summary}}</small></span>
<span class="st">{{if index $.Free .Code}}Free{{else if index $.Owned .Id}}Unlocked{{else}}Free tries, then KES {{.Price}}{{end}}{{with index $.Best .Id}}<em>Best score {{.}}%</em>{{end}}</span></a></li>{{end}}
</ul>
