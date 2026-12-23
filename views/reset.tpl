<h1>Choose a new password</h1>
<form class="auth" method="post" action="/reset/{{.Token}}">
<label>New password (8 to 72 characters)<input type="password" name="password" minlength="8" maxlength="72" autocomplete="new-password" required></label>
<button>Save new password</button>
</form>
