// AeroPrep interactions. Works with the existing pages; no other template changes needed.
(function () {
    var $ = function (s, r) { return (r || document).querySelector(s); };
    var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
    var root = document.documentElement;
  
    // light / dark switch, remembered on this device
    var tb = $('#theme');
    function setTheme(t) { root.setAttribute('data-theme', t); if (tb) tb.textContent = t === 'dark' ? '☀' : '☾'; try { localStorage.setItem('theme', t); } catch (e) {} }
    var saved; try { saved = localStorage.getItem('theme'); } catch (e) {}
    setTheme(saved || (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
    if (tb) tb.onclick = function () { setTheme(root.getAttribute('data-theme') === 'dark' ? 'light' : 'dark'); };
  
    // menu button on small screens
    var mb = $('#menu'), nav = $('.bar nav');
    if (mb && nav) mb.onclick = function () { mb.setAttribute('aria-expanded', nav.classList.toggle('open')); };
  
    // search box above the module list
    var mods = $('.mods');
    if (mods) {
      var f = document.createElement('input'); f.type = 'search'; f.placeholder = 'Search modules, e.g. 11 or propeller'; f.className = 'find'; f.setAttribute('aria-label', 'Search modules');
      mods.parentNode.insertBefore(f, mods);
      f.oninput = function () { var v = f.value.toLowerCase(); $$('li', mods).forEach(function (li) { li.hidden = li.textContent.toLowerCase().indexOf(v) < 0; }); };
    }
  
    // exam question grid: collapsible on phones, keeps the current number in view
    var pal = $('form .pal');
    if (pal && window.innerWidth < 600) {
      var b = document.createElement('button'); b.type = 'button'; b.className = 'btn ghost paltoggle'; b.textContent = 'Show question grid';
      pal.parentNode.insertBefore(b, pal); pal.hidden = true;
      b.onclick = function () { pal.hidden = !pal.hidden; b.textContent = pal.hidden ? 'Show question grid' : 'Hide question grid'; if (!pal.hidden) { var c = $('.cur', pal); if (c) c.scrollIntoView({ block: 'nearest' }); } };
    }
  
    // keyboard: A B C (or 1 2 3) pick, arrows move, F flags, Enter submits
    var q = $('.q');
    if (q && $('input[type=radio]:not(:disabled)', q)) {
      var hint = document.createElement('p'); hint.className = 'keys'; hint.textContent = 'Keyboard: A, B, C to answer. Arrow keys to move. F to flag. Enter to continue.'; q.parentNode.appendChild(hint);
    }
    document.addEventListener('keydown', function (e) {
      if (e.ctrlKey || e.metaKey || e.altKey || /TEXTAREA|SELECT/.test(e.target.tagName) || (e.target.tagName === 'INPUT' && !/radio|checkbox/.test(e.target.type))) return;
      var radios = $$('.q input[type=radio]:not(:disabled)'), k = e.key.toLowerCase();
      var i = 'abcd'.indexOf(k); if (i < 0) i = '1234'.indexOf(k);
      if (k.length === 1 && i >= 0 && radios[i]) { radios[i].checked = true; radios[i].focus(); e.preventDefault(); return; }
      var next = $('button[name=nav][value=next]'), prev = $('button[name=nav][value=prev]'), flag = $('input[name=flag]');
      if (k === 'f' && flag) flag.checked = !flag.checked;
      else if (k === 'arrowright' && next) { e.preventDefault(); next.click(); }
      else if (k === 'arrowleft' && prev && !prev.disabled) { e.preventDefault(); prev.click(); }
      else if (k === 'enter' && !/BUTTON|A/.test(e.target.tagName)) { var go = next || $('.q ~ button') || $('button:not(.linkbtn):not(.vh):not(#theme):not(#menu)', $('main')); if (go) { e.preventDefault(); go.click(); } }
    });
  
    // tap a notice to dismiss it; show a busy state so buttons are not pressed twice
    $$('.flash').forEach(function (n) { n.onclick = function () { n.remove(); }; });
    document.addEventListener('submit', function (e) { if (e.defaultPrevented) return; setTimeout(function () { document.body.classList.add('busy'); }, 0); });
    window.addEventListener('pageshow', function () { document.body.classList.remove('busy'); });
  })();
  