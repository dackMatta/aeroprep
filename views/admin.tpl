<h1>Question reports</h1>
{{if not .Reports}}<p class="lead">No open reports.</p>{{end}}
{{range .Reports}}<div class="box rpt">
<p class="meta"><b>{{.Module}}</b>, sub-module {{.Topic}}, {{.When}}: <em>{{.Reason}}</em></p>
{{if .Note}}<p><b>Note:</b> {{.Note}}</p>{{end}}
<p>{{.Text}}</p>
{{$a := .Ans}}<ul>{{range $i, $o := .Opts}}{{if $o}}<li class="{{if eq $i $a}}ok{{end}}">{{$o}}{{if eq $i $a}} (marked correct){{end}}</li>{{end}}{{end}}</ul>
{{if .Explain}}<p class="meta">Current reason: {{.Explain}}</p>{{end}}
<form method="post" action="/admin/reports/resolve"><input type="hidden" name="id" value="{{.ID}}"><button class="ghost btn">Mark resolved</button></form>
</div>{{end}}