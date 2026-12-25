<h1>All-access pass</h1>
{{if .Active}}<p class="lead">Your pass is active until {{.Until}}.</p>
{{else}}<p class="lead">Every module's reference documents for {{.Days}} days. KES {{.Price}}, one payment.</p>
<form class="auth" method="post" action="/pass"><label>M-Pesa number<input name="phone" inputmode="tel" placeholder="0712 345 678" required></label><button>Pay KES {{.Price}}</button></form>{{end}}