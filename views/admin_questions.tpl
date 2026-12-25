<h1>Questions</h1>
<form method="get" action="/admin/q"><label>Module<input name="m" value="{{.M}}" placeholder="M8"></label><label>Words in the question<input name="s" value="{{.S}}"></label><button>Search</button></form>
<ul class="subs">{{range .Rows}}<li><a href="/admin/q/{{.Id}}"><span>{{.Text}}</span><small>{{.Topic}}</small></a></li>{{end}}</ul>