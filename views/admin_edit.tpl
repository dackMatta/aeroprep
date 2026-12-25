<a class="back" href="/admin/q">Back to search</a>
<form class="box" method="post" action="/admin/q/{{.Q.Id}}">
<label>Question<textarea name="text" rows="3" required>{{.Q.Text}}</textarea></label>
<label>A<input name="a" value="{{.Q.A}}"></label><label>B<input name="b" value="{{.Q.B}}"></label>
<label>C<input name="c" value="{{.Q.C}}"></label><label>D<input name="d" value="{{.Q.D}}"></label>
<label>Correct answer<select name="answer">
<option value="0" {{if eq .Q.Answer 0}}selected{{end}}>A</option><option value="1" {{if eq .Q.Answer 1}}selected{{end}}>B</option>
<option value="2" {{if eq .Q.Answer 2}}selected{{end}}>C</option><option value="3" {{if eq .Q.Answer 3}}selected{{end}}>D</option></select></label>
<label>Sub-module<input name="topic" value="{{.Q.Topic}}"></label>
<label>Explanation<textarea name="explain" rows="3">{{.Q.Explain}}</textarea></label>
<button>Save</button></form>