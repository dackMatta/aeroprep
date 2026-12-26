
<!doctype html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width,initial-scale=1">

    <link rel="manifest" href="/static/manifest.json">
    <link rel="icon" href="/static/icon.svg">

    <meta name="theme-color" content="#0B1F3A">

    <title>AeroPrep: Part-66 module revision</title>

    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link href="https://fonts.googleapis.com/css2?family=Barlow:wght@400;500;600&family=Barlow+Condensed:wght@600;700&display=swap" rel="stylesheet">

    <link rel="stylesheet" href="/static/css/app.css">
</head>

<body>
<header class="bar">
    <a class="brand" href="/">AeroPrep</a>

    <nav>
        {{if .Uid}}
            {{if .Admin}}
                <a href="/admin/reports">Reports</a>
            {{end}}

            <span>
                {{.Name}}
                <a href="/pass">All-access</a>
            </span>

            <a href="/logout">Log out</a>
        {{else}}
            <a href="/login">Log in</a>
            <a class="btn" href="/register">Create account</a>
        {{end}}
    </nav>
</header>

{{if .Flash}}
    <p class="flash" role="status">{{.Flash}}</p>
{{end}}

{{if and .Uid (not .Verified)}}
<form method="post" action="/verify/resend" class="verify">
    <span>Please confirm your email address. We sent you a link.</span>
    <button class="linkbtn">Send it again</button>
</form>
{{end}}

<main>
    {{.LayoutContent}}
</main>

<footer>
    Revision aid only. Always study from current approved data and your training organisation’s syllabus.
    <br>
    <a href="/terms">Terms</a> |
    <a href="/privacy">Privacy</a> |
    <a href="/refunds">Refunds</a>
</footer>

</body>
</html>
