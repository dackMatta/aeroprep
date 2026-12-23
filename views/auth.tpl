<h1>{{if eq .Mode "register"}}Create your account{{else}}Log in{{end}}</h1>
<form class="auth" method="post" action="/{{.Mode}}">
<p><a href="/forgot">Forgot your password?</a></p>
{{if eq .Mode "register"}}<label>Name<input name="name" autocomplete="name" required></label>{{end}}
<p class="hint">By creating an account you agree to our <a href="/terms">terms</a> and <a href="/privacy">privacy policy</a>.</p>
<label>Email<input type="email" name="email" autocomplete="email" required></label>
<label>Password<input type="password" name="password" minlength="8" autocomplete="{{if eq .Mode "register"}}new-password{{else}}current-password{{end}}" required></label>
<button>{{if eq .Mode "register"}}Create account{{else}}Log in{{end}}</button>
</form>
<p>{{if eq .Mode "register"}}Already registered? <a href="/login">Log in</a>{{else}}New here? <a href="/register">Create an account</a>{{end}}</p>
