<a class="back" href="/module/{{.M.Id}}">{{.M.Code}} {{.M.Title}}</a>
{{if .Choice}}
<div class="choice">
<h1>Test in progress</h1>
<p class="lead">{{if .Topic}}{{.Topic}}{{else}}Full test{{end}}: {{.Saved.Done}} of {{.Saved.Total}} answered{{if not .Topic}}{{else}}, {{.Saved.Score}} correct{{end}}.</p>
<div class="acts">
<a class="btn" href="/test/{{.M.Id}}?resume=1{{if .TopicKey}}&topic={{.TopicKey}}{{end}}">Continue where I left off</a>
<a class="btn ghost" href="/test/{{.M.Id}}?new=1{{if .TopicKey}}&topic={{.TopicKey}}{{end}}" onclick="return confirm('Restart from question 1? Your saved progress will be lost.')">Restart from the beginning</a>
</div></div>

{{else if .Finished}}
<h1 class="{{if .Pass}}pass{{else}}fail{{end}}">{{.Pct}}% {{if .Pass}}Pass{{else}}Not yet{{end}}</h1>
{{if .TimedOut}}<p class="fb fail">Time is up. {{.Unanswered}} questions were left unanswered and count as wrong.</p>{{end}}
<div class="stats">
<div><b>{{.Total}}</b><small>total questions</small></div>
<div><b>{{.Score}}</b><small>correct</small></div>
<div class="bad"><b>{{.Wrong}}</b><small>wrong</small></div>
<div><b>{{.Pct}}%</b><small>final score</small></div>
</div>
<p class="lead">{{if .Topic}}{{.Topic}}. {{end}}{{if .Pass}}You cleared the 75% mark.{{else}}You need 75% to pass. Review the questions you missed below, then retake the test.{{end}}</p>
<a class="btn" href="/test/{{.M.Id}}?new=1{{if .TopicKey}}&topic={{.TopicKey}}{{end}}">Retake test</a>

{{if .Breakdown}}<h2 class="mh">Score by sub-module</h2>
<ul class="bd">{{range .Breakdown}}<li class="{{if lt .Pct 75}}weak{{end}}"><span>{{.Label}}</span><progress max="100" value="{{.Pct}}"></progress><b>{{.Pct}}%</b><small>{{.Right}}/{{.Total}}</small></li>{{end}}</ul>
<p class="hint">Sub-modules below 75% are marked in red. Revise these first.</p>{{end}}

{{if .Missed}}<h2 class="mh">Questions you answered wrongly ({{len .Missed}})</h2>
{{range .Missed}}<fieldset class="q"><legend>Question {{.Pos}}. {{.Text}}</legend>
{{$p := .Pick}}{{$a := .Ans}}{{range $i, $o := .Opts}}{{if $o}}<label class="{{if eq $i $a}}ok{{else if eq $i $p}}no{{end}}"><input type="radio" disabled{{if eq $i $p}} checked{{end}}> {{$o}}</label>{{end}}{{end}}
<p class="fb fail">{{if ge .Pick 0}}Your answer: {{index .Opts .Pick}}. {{else}}Not answered. {{end}}Correct answer: {{index .Opts .Ans}}</p>
{{if .Explain}}<p class="why">{{.Explain}}</p>{{end}}
<details class="rep"><summary>Report a problem with this question</summary>
<form method="post" action="/report">
<input type="hidden" name="qid" value="{{.ID}}"><input type="hidden" name="back" value="/test/{{$.M.Id}}">
<label>What is wrong?<select name="reason"><option>Wrong answer</option><option>Unclear question</option><option>Typing mistake</option><option>Wrong sub-module</option><option>Other</option></select></label>
<label>Details (optional)<textarea name="note" maxlength="500" rows="3"></textarea></label>
<button>Send report</button></form></details>
</fieldset>{{end}}{{end}}

{{else if .Review}}
{{template "exam-timer" .}}
<h1>Review before you submit</h1>
<p class="lead">{{.AnsweredCount}} of {{.Total}} answered.{{if .UnansweredNums}} {{len .UnansweredNums}} not answered.{{end}}{{if .FlaggedNums}} {{len .FlaggedNums}} flagged.{{end}} Click a number to go back to that question.</p>
<div class="pal">{{range .Palette}}<a class="pb {{.State}}{{if .Flag}} flag{{end}}" href="/test/{{$.M.Id}}?go={{.N}}">{{.N}}</a>{{end}}</div>
<p class="legend"><span class="k done"></span>Answered <span class="k todo"></span>Not answered <span class="k flag"></span>Flagged</p>
{{if .UnansweredNums}}<p class="miss">Not answered: {{range .UnansweredNums}}<a href="/test/{{$.M.Id}}?go={{.}}">Q{{.}}</a> {{end}}</p>{{end}}
{{if .FlaggedNums}}<p class="flagged">Flagged for review: {{range .FlaggedNums}}<a href="/test/{{$.M.Id}}?go={{.}}">Q{{.}}</a> {{end}}</p>{{end}}
<div class="acts">
<a class="btn ghost" href="/test/{{.M.Id}}">Back to the exam</a>
<form method="post" action="/test/{{.M.Id}}/finish" onsubmit="return confirm('Submit the exam now? You cannot change your answers afterwards.')"><button>Submit exam</button></form>
</div>

{{else if .Timed}}
{{template "exam-timer" .}}
<form method="post" action="/test/{{.M.Id}}">
<button type="submit" name="nav" value="stay" class="vh" tabindex="-1" aria-hidden="true"></button>
<input type="hidden" name="n" value="{{.N}}">
<div class="tools"><button name="nav" value="exit" class="linkbtn">Save and exit</button></div>
<fieldset class="q"><legend>{{.Q.Text}}</legend>
{{range $i, $o := .Q.Opts}}{{if $o}}<label><input type="radio" name="pick" value="{{$i}}"{{if eq $i $.Q.Pick}} checked{{end}}> {{$o}}</label>{{end}}{{end}}
</fieldset>
<label class="flagbox"><input type="checkbox" name="flag" value="1"{{if .Flagged}} checked{{end}}> Flag this question for review</label>
<div class="pal">{{range .Palette}}<button name="nav" value="{{.N}}" class="pb {{.State}}{{if .Flag}} flag{{end}}{{if .Cur}} cur{{end}}">{{.N}}</button>{{end}}</div>
<p class="legend"><span class="k done"></span>Answered <span class="k todo"></span>Not answered <span class="k flag"></span>Flagged</p>
<div class="navbar">
<button name="nav" value="prev" class="btn ghost"{{if eq .N 1}} disabled{{end}}>Previous</button>
<button name="nav" value="clear" class="btn ghost">Clear answer</button>
<button name="nav" value="next">{{if .Last}}Review answers{{else}}Next{{end}}</button>
<button name="nav" value="review" class="btn ghost">Review and submit</button>
</div>
</form>

{{else}}
{{if .Topic}}<p class="prog">{{.Topic}}</p>{{end}}
<div class="tools"><a href="/module/{{.M.Id}}">Save and exit</a></div>
<div class="stats">
<div><b>{{.N}}</b><small>of {{.Total}} questions</small></div>
<div><b>{{.Live}}%</b><small>current score</small></div>
<div><b>{{.Score}}</b><small>correct</small></div>
<div class="bad"><b>{{.Wrong}}</b><small>wrong</small></div>
</div>
{{if .WrongNums}}<p class="miss">Wrong so far: {{range .WrongNums}}Q{{.}} {{end}}</p>{{end}}
<progress max="{{.Total}}" value="{{.N}}"></progress>
{{if .Answered}}
<fieldset class="q"><legend>{{.Q.Text}}</legend>
{{range $i, $o := .Q.Opts}}{{if $o}}<label class="{{if eq $i $.Q.Ans}}ok{{else if eq $i $.Q.Pick}}no{{end}}"><input type="radio" disabled{{if eq $i $.Q.Pick}} checked{{end}}> {{$o}}</label>{{end}}{{end}}
<p class="fb {{if .Right}}pass{{else}}fail{{end}}">{{if .Right}}Correct.{{else}}Incorrect. The correct answer is: {{index .Q.Opts .Q.Ans}}{{end}}</p>
{{if and (not .Right) .Q.Explain}}<p class="why">{{.Q.Explain}}</p>{{end}}
<details class="rep"><summary>Report a problem with this question</summary>
<form method="post" action="/report">
<input type="hidden" name="qid" value="{{.Q.ID}}"><input type="hidden" name="back" value="/test/{{.M.Id}}">
<label>What is wrong?<select name="reason"><option>Wrong answer</option><option>Unclear question</option><option>Typing mistake</option><option>Wrong sub-module</option><option>Other</option></select></label>
<label>Details (optional)<textarea name="note" maxlength="500" rows="3"></textarea></label>
<button>Send report</button></form></details>
</fieldset>
<form method="post" action="/test/{{.M.Id}}/next"><button>{{if .Last}}See results{{else}}Next question{{end}}</button></form>
{{else}}
<form method="post" action="/test/{{.M.Id}}">
<fieldset class="q"><legend>{{.Q.Text}}</legend>
{{range $i, $o := .Q.Opts}}{{if $o}}<label><input type="radio" name="pick" value="{{$i}}" required> {{$o}}</label>{{end}}{{end}}
</fieldset>
<button>Check answer</button>
</form>
{{end}}
{{end}}

{{define "exam-timer"}}
<div class="timer"><div class="qn">{{if .Review}}Review answers{{else}}Question <b>{{.N}}</b> of {{.Total}}{{end}}</div><div class="clk"><span>Time left</span><b id="clock">--:--</b></div></div>
<script>
(function () {
  var el = document.getElementById('clock'), bar = document.querySelector('.timer');
  if (!el) return;
  var end = Date.now() + {{.SecsLeft}} * 1000;
  function pad(n) { return n < 10 ? '0' + n : n; }
  function tick() {
    var s = Math.max(0, Math.round((end - Date.now()) / 1000));
    var h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60);
    el.textContent = (h > 0 ? h + ':' + pad(m) : pad(m)) + ':' + pad(s % 60);
    bar.className = 'timer' + (s <= 300 ? ' low' : (s <= 900 ? ' mid' : ''));
    if (s <= 0) { location.href = location.pathname; return; }
    setTimeout(tick, 250);
  }
  tick();
})();
</script>
{{end}}