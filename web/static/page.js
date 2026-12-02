(function () {
  "use strict";

  var $ = function (id) { return document.getElementById(id); };
  var art = $("art"), msg = $("msg"), said = $("said");
  var cowTrigger = $("cowTrigger"), moodTrigger = $("moodTrigger");
  var cowVal = $("cowVal"), moodVal = $("moodVal"), think = $("think");
  var picker = $("picker"), filter = $("filter"), options = $("options"), empty = $("empty");
  var statusEl = $("status"), alertEl = $("alert"), capnote = $("capnote");
  var main = document.querySelector("main");

  // The server rendered these; read them back rather than the query string, so
  // a value it rejected (and replaced with the default) cannot survive here.
  var state = {
    cow: cowVal.textContent,
    mood: moodVal.textContent === "none" ? "" : moodVal.textContent,
    action: think.getAttribute("aria-pressed") === "true" ? "think" : "say"
  };
  var lists = { cows: [state.cow], moods: [] };
  var seq = 0, timer = null, ctl = null, composing = false, renderAlert = "";
  var pick = null;

  // The server renders the cap and the empty-state line; the client keeps no
  // copy of either. A missing attribute is a template bug, not a default.
  var CAP = Number(main.dataset.cap) || 0;
  var DEFAULT_TEXT = main.dataset.default;
  var encoder = new TextEncoder();
  var columns = Number(main.dataset.columns) || 40;

  function say(t) {
    statusEl.textContent = "";
    requestAnimationFrame(function () { statusEl.textContent = t; });
  }

  // Byte-aware: a UTF-16 slice can split a surrogate pair, and the cap is bytes.
  function truncateBytes(s, max) {
    if (encoder.encode(s).length <= max) return s;
    var used = 0, end = 0;
    for (var ch of s) {
      var n = encoder.encode(ch).length;
      if (used + n > max) break;
      used += n;
      end += ch.length;
    }
    return s.slice(0, end);
  }

  // navigator.clipboard is undefined on an insecure origin, so the access
  // itself throws; the caller must still reach its failure path.
  function copy(text) {
    if (!navigator.clipboard || !navigator.clipboard.writeText) {
      return Promise.reject(new Error("clipboard unavailable"));
    }
    return navigator.clipboard.writeText(text);
  }

  function autoGrow() {
    var lh = parseFloat(getComputedStyle(msg).lineHeight) || 22;
    msg.style.height = "auto";
    msg.style.height = Math.min(msg.scrollHeight, 3 * lh) + "px";
  }

  function apply(text) {
    // cols = max(columns + 4, widest art line): the balloon never exceeds
    // columns + 4, so only a cow wider than the bubble moves this. The message
    // length never does, and neither does the viewport. Code points, not UTF-16
    // units, so this matches the server's len([]rune(line)) for astral text.
    var widest = 0;
    text.split("\n").forEach(function (line) {
      var n = Array.from(line).length;
      if (n > widest) widest = n;
    });
    art.style.setProperty("--cols", Math.max(columns + 4, widest));
    art.textContent = text;
  }

  function render() {
    // The capnote promises that the rest of an over-cap message is not sent, and
    // every path that renders (typing, /think, a pick, a resize) goes through
    // here, so the truncation belongs here rather than in the input handler.
    var text = CAP ? truncateBytes(msg.value, CAP) : msg.value;
    text = text.trim() ? text : DEFAULT_TEXT;
    // The reading-order equivalent carries the message, not the art: the art's
    // characters are soup and stay out of the accessibility tree entirely.
    said.textContent = (state.action === "think" ? "a cow thinks: " : "a cow says: ") + text;
    var my = ++seq;
    if (ctl) ctl.abort();
    ctl = new AbortController();
    fetch("/api/moo", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        text: text, cow: state.cow, mood: state.mood,
        action: state.action, columns: columns
      }),
      signal: ctl.signal
    }).then(function (r) {
      if (r.ok) return r.json();
      if (r.status === 400) return r.json().then(function (e) { throw { said: e.error }; });
      throw new Error(String(r.status));
    }).then(function (data) {
      if (my !== seq) return;
      var out = data.output;
      // The fence is stripped by position: the server emits exactly
      // "```\n" + output + "\n```" and nothing else.
      apply(out.indexOf("```\n") === 0 ? out.slice(4, -4) : out);
      renderAlert = alertEl.textContent = "";
    }).catch(function (e) {
      if (e.name === "AbortError") return;
      renderAlert = alertEl.textContent = e.said || "couldn't reach gowsay. type to retry.";
    });
  }

  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(render, 250);
  }

  // ---- the herd: an inline listbox, the page's own material ----

  function optionId(i) { return "opt-" + i; }
  function current(kind) { return kind === "cow" ? state.cow : (state.mood || "none"); }

  function drawOptions() {
    var q = filter.value.trim().toLowerCase();
    var items = pick.items.filter(function (n) { return n.indexOf(q) >= 0; });
    pick.shown = items;
    pick.active = Math.max(0, Math.min(pick.active, items.length - 1));
    options.replaceChildren();
    empty.hidden = items.length > 0;
    items.forEach(function (name, i) {
      var li = document.createElement("li");
      li.id = optionId(i);
      li.setAttribute("role", "option");
      li.setAttribute("aria-selected", name === current(pick.kind) ? "true" : "false");
      if (i === pick.active) li.classList.add("active");
      var mark = document.createElement("span");
      mark.className = "mark";
      mark.textContent = name === current(pick.kind) ? "*" : "";
      var label = document.createElement("span");
      label.textContent = name;
      li.append(mark, label);
      li.addEventListener("mousedown", function (e) { e.preventDefault(); });
      li.addEventListener("click", function () { pick.active = i; choose(name); });
      options.append(li);
    });
    filter.setAttribute("aria-activedescendant", items.length ? optionId(pick.active) : "");
    // The list scrolls itself; never the page.
    var row = options.children[pick.active];
    if (row) {
      if (!pick.opened) {
        options.scrollTop = Math.max(0, row.offsetTop - (options.clientHeight - row.offsetHeight) / 2);
      } else if (row.offsetTop < options.scrollTop) {
        options.scrollTop = row.offsetTop;
      } else if (row.offsetTop + row.offsetHeight > options.scrollTop + options.clientHeight) {
        options.scrollTop = row.offsetTop + row.offsetHeight - options.clientHeight;
      }
    }
    pick.opened = true;
  }

  // The popup anchors once, to the trigger's viewport rect, and stays there while
  // it is open: a cow that renders taller must not move the list being picked
  // from. Fixed positioning also keeps it out of the flow, so an open list adds
  // no page scroll at any width.
  function placePicker(trigger) {
    var rect = trigger.getBoundingClientRect();
    var row = $("controls").getBoundingClientRect();
    var gap = 6, pad = 8, MIN = 120, HMAX = 16 * 16;
    var width = Math.min(innerWidth <= 480 ? row.width : 18 * 16, innerWidth - 2 * pad);
    picker.style.width = width + "px";
    picker.style.left = Math.max(pad, Math.min(rect.left, innerWidth - width - pad)) + "px";
    var below = innerHeight - rect.bottom - gap - pad;
    var above = rect.top - gap - pad;
    if (below >= MIN || above < MIN) {
      picker.style.top = (rect.bottom + gap) + "px";
      picker.style.maxHeight = Math.max(MIN, Math.min(below, HMAX)) + "px";
    } else {
      var h = Math.min(above, HMAX);
      picker.style.top = (rect.top - gap - h) + "px";
      picker.style.maxHeight = h + "px";
    }
  }

  function openPicker(kind, trigger) {
    var items = kind === "cow" ? lists.cows : ["none"].concat(lists.moods);
    pick = { kind: kind, items: items, active: 0, shown: [], trigger: trigger, opened: false };
    pick.active = Math.max(0, pick.items.indexOf(current(kind)));
    $("pickerTitle").textContent = (kind === "cow" ? "cows " : "moods ") + items.length;
    options.setAttribute("aria-label", kind === "cow" ? "cows" : "moods");
    filter.value = "";
    filter.setAttribute("aria-label", "filter " + (kind === "cow" ? "cows" : "moods"));
    picker.hidden = false;
    trigger.setAttribute("aria-expanded", "true");
    placePicker(trigger);
    drawOptions();
    if (matchMedia("(pointer: fine)").matches) filter.focus();
  }

  function closePicker(refocus) {
    if (!pick) return;
    var trigger = pick.trigger;
    picker.hidden = true;
    trigger.setAttribute("aria-expanded", "false");
    pick = null;
    if (refocus) trigger.focus();
  }

  function choose(name) {
    var kind = pick.kind;
    if (kind === "cow") { state.cow = name; cowVal.textContent = name; say("cow: " + name); }
    else { state.mood = name === "none" ? "" : name; moodVal.textContent = name; say("mood: " + name); }
    schedule();
    // The pick applies and the list stays open, so the next cow is one click
    // away. Escape, an outside press, the other trigger, a second trigger
    // press, focusout, scroll or resize close it; a pick never does.
    drawOptions();
  }

  function move(delta) {
    if (!pick || !pick.shown.length) return;
    pick.active = (pick.active + delta + pick.shown.length) % pick.shown.length;
    drawOptions();
  }

  cowTrigger.addEventListener("click", function () {
    if (pick && pick.kind === "cow") closePicker(true);
    else { closePicker(false); openPicker("cow", cowTrigger); }
  });
  moodTrigger.addEventListener("click", function () {
    if (pick && pick.kind === "mood") closePicker(true);
    else { closePicker(false); openPicker("mood", moodTrigger); }
  });

  filter.addEventListener("input", function () { pick.active = 0; drawOptions(); });
  // Key handling sits on the document so Escape and the arrows work whichever
  // element inside the popup holds focus — including the trigger, which is where
  // focus stays on a coarse pointer.
  addEventListener("keydown", function (e) {
    if (!pick) return;
    if (e.key === "Escape") { e.preventDefault(); closePicker(true); }
    else if (e.key === "ArrowDown") { e.preventDefault(); move(1); }
    else if (e.key === "ArrowUp") { e.preventDefault(); move(-1); }
    else if (e.key === "Enter" && e.target === filter) {
      e.preventDefault();
      var n = pick.shown[pick.active];
      if (n) choose(n);
    } else if (e.key === "Tab") closePicker(false);
  });
  picker.addEventListener("focusout", function (e) {
    if (pick && e.relatedTarget && !picker.contains(e.relatedTarget) &&
        e.relatedTarget !== pick.trigger) closePicker(false);
  });
  addEventListener("pointerdown", function (e) {
    if (pick && !picker.contains(e.target) && !pick.trigger.contains(e.target)) closePicker(false);
  });
  // A viewport-anchored popup would hang in the wrong place if the page scrolled
  // under it.
  addEventListener("scroll", function (e) {
    if (pick && !picker.contains(e.target)) closePicker(false);
  }, { capture: true, passive: true });

  // ---- the rest ----

  msg.addEventListener("compositionstart", function () { composing = true; });
  msg.addEventListener("compositionend", function () { composing = false; schedule(); });

  msg.addEventListener("input", function () {
    autoGrow();
    if (composing) return;
    capnote.hidden = !CAP || encoder.encode(msg.value).length <= CAP;
    schedule();
  });

  think.addEventListener("click", function () {
    state.action = state.action === "think" ? "say" : "think";
    think.setAttribute("aria-pressed", state.action === "think" ? "true" : "false");
    say(state.action === "think" ? "thinking" : "saying");
    schedule();
  });

  $("copy").addEventListener("click", function () {
    var btn = $("copy");
    copy(art.textContent + "\n").then(function () {
      // success clears any copy or share notice; the render's message stays
      if (alertEl.textContent !== renderAlert) alertEl.textContent = renderAlert;
      say("copied");
      btn.textContent = "copied";
      btn.classList.add("done");
      setTimeout(function () { btn.textContent = "copy"; btn.classList.remove("done"); }, 2000);
    }).catch(function () { alertEl.textContent = "copy failed"; });
  });

  $("share").addEventListener("click", function () {
    var btn = $("share");
    var q = new URLSearchParams();
    if (msg.value.trim()) q.set("t", msg.value);
    if (state.cow !== "default") q.set("c", state.cow);
    if (state.mood) q.set("m", state.mood);
    if (state.action === "think") q.set("a", "think");
    var url = location.origin + location.pathname + (q.toString() ? "?" + q : "");
    if (url.length > 2000) { alertEl.textContent = "message too long to link: copy the cow"; return; }
    copy(url).then(function () {
      history.replaceState(null, "", url);
      // success clears any copy or share notice; the render's message stays
      if (alertEl.textContent !== renderAlert) alertEl.textContent = renderAlert;
      say("link copied");
      btn.textContent = "link copied";
      btn.classList.add("done");
      setTimeout(function () { btn.textContent = "share"; btn.classList.remove("done"); }, 2000);
    }).catch(function () { alertEl.textContent = "share failed"; });
  });

  function load() {
    return Promise.all([
      fetch("/api/cows").then(function (r) { return r.json(); }),
      fetch("/api/moods").then(function (r) { return r.json(); })
    ]).then(function (res) {
      lists.cows = res[0].cows;
      lists.moods = res[1].moods;
      if (lists.cows.indexOf(state.cow) < 0) { state.cow = "default"; cowVal.textContent = "default"; }
      if (state.mood && lists.moods.indexOf(state.mood) < 0) { state.mood = ""; moodVal.textContent = "none"; }
    }).catch(function () { /* the lists are needed only for the picker */ });
  }

  addEventListener("keydown", function () { document.documentElement.dataset.modality = "keyboard"; }, { once: true });
  addEventListener("pointerdown", function () { document.documentElement.dataset.modality = "pointer"; }, { once: true });
  addEventListener("resize", function () {
    if (pick) closePicker(false);
    clearTimeout(timer);
    timer = setTimeout(render, 250);
  });

  if (CAP && encoder.encode(msg.value).length > CAP) {
    msg.value = truncateBytes(msg.value, CAP);
    capnote.hidden = false;
  }
  autoGrow();
  load();
  if (matchMedia("(pointer: fine)").matches && !location.search) msg.focus({ preventScroll: true });
})();
