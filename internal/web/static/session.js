// Session workspace: polls status, drives the start-up modal, timer, grading and finish.
(function () {
  const root = document.getElementById("ws");
  const L = { session: root.dataset.session, hints: JSON.parse(root.dataset.hints || "[]"), playground: root.dataset.playground === "true" };
  const $ = (id) => document.getElementById(id);
  const esc = (t) => String(t ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const api = (p, opts) => fetch(`/api/sessions/${L.session}${p}`, Object.assign({ credentials: "same-origin" }, opts));
  const ENDED = ["Finished", "Expired", "Interrupted", "Failed"];
  let last = null, termLoaded = false, hintsUsed = 0, poll = 1000, clockSkew = 0;

  function renderSteps(s) {
    const icon = (st) => st === "done" ? "ci-pass" : st === "failed" ? "ci-fail" : st === "running" ? "ci-running" : "";
    $("steps").innerHTML = (s.steps || []).map((st) =>
      `<li class="${st.state}"><i class="ci ${icon(st.state)}"></i>${esc(st.name)}` +
      `${st.state === "done" ? `<span class="t">${(st.seconds || 0).toFixed(1)} s</span>` : ""}</li>`).join("");
    $("prov-t").textContent = Number(s.provisionSeconds || s.elapsed || 0).toFixed(1) + " s";
    $("prov-msg").textContent = s.phase === "Failed" ? s.message : "";
  }

  function renderGrade(g) {
    if (!g || L.playground) return;
    const byId = Object.fromEntries(g.checks.map((c) => [c.id, c]));
    document.querySelectorAll("#checks li[data-id]").forEach((li) => {
      const c = byId[li.dataset.id];
      if (!c) return;
      li.querySelector(".ci").className = "ci " + (c.passed ? "ci-pass" : "ci-fail");
      li.querySelector(".msg").textContent = c.passed ? "" : (c.message || "");
    });
    const hidden = g.checks.filter((c) => c.hidden);
    document.querySelectorAll("#checks li.hidden-row").forEach((li, i) => {
      const c = hidden[i];
      if (!c) return;
      li.classList.remove("muted");
      li.innerHTML = `<i class="ci ${c.passed ? "ci-pass" : "ci-fail"}"></i><span>${esc(c.title)}</span><small class="msg"></small>`;
    });
    $("score").textContent = `Score ${g.score} / ${g.max}`;
  }

  function fmt(sec) {
    const neg = sec < 0; sec = Math.abs(Math.floor(sec));
    return (neg ? "+" : "") + String(Math.floor(sec / 60)).padStart(2, "0") + ":" + String(sec % 60).padStart(2, "0");
  }

  function tick() {
    if (!last || !last.expiresAt || last.phase !== "Ready") return;
    const left = (new Date(last.expiresAt) - (Date.now() + clockSkew)) / 1000;
    const t = $("timer");
    t.textContent = left >= 0 ? `${fmt(left)} left` : `grace ${fmt(-left)} / ${last.graceMinutes}:00`;
    t.classList.toggle("over", left < 0);
  }
  setInterval(tick, 1000);

  async function refresh() {
    let s;
    try {
      const r = await api("");
      if (!r.ok) throw new Error(r.status);
      s = await r.json();
    } catch (e) { setTimeout(refresh, 3000); return; }
    try { render(s); } catch (e) { console.error("render", e); }
    if (ENDED.includes(s.phase)) return;
    setTimeout(refresh, s.phase === "Ready" ? poll : 500);
  }

  function render(s) {
    last = s;
    clockSkew = new Date(s.now) - Date.now();
    const starting = s.phase === "Pending" || s.phase === "Provisioning" || s.phase === "Failed";
    $("prov").hidden = !starting;
    if (starting) renderSteps(s);
    if (s.phase === "Ready") {
      if (!termLoaded && s.terminalURL) { $("term").src = s.terminalURL; termLoaded = true; }
      if ($("btn-grade")) {
        $("btn-grade").disabled = s.gradePending;
        $("btn-grade").textContent = s.gradePending ? "Grading…" : "Grade";
      }
      $("btn-finish").disabled = false;
      poll = s.gradePending ? 700 : 4000;
    }
    renderGrade(s.grade);
    tick();
    if (["Finished", "Expired", "Interrupted"].includes(s.phase)) {
      if ($("btn-grade")) $("btn-grade").disabled = true;
      $("btn-finish").disabled = true;
      $("term").src = "about:blank";
      $("ended").hidden = false;
      $("ended-title").textContent = { Finished: "Session finished", Expired: "Time is up", Interrupted: "Session interrupted" }[s.phase];
      $("ended-score").textContent = s.grade && s.grade.max ? `${s.grade.score} / ${s.grade.max}` : "";
      $("ended-body").textContent = s.phase === "Interrupted" ? s.message :
        L.playground ? "Your playground cluster has been deleted." :
        "Your score is saved to your profile and the leaderboard. The cluster has been deleted.";
    }
  }

  if ($("btn-grade")) $("btn-grade").onclick = async () => {
    $("btn-grade").disabled = true; $("btn-grade").textContent = "Grading…";
    await api("/grade", { method: "POST" });
    poll = 500; setTimeout(refresh, 400);
  };
  $("btn-finish").onclick = async () => {
    const msg = L.playground ? "End the playground? The cluster will be deleted." :
      "Finish the session? It will be graded one last time and the cluster deleted.";
    if (!confirm(msg)) return;
    $("btn-finish").disabled = true;
    await api("/finish", { method: "POST" });
    setTimeout(refresh, 500);
  };
  if ($("btn-hint")) $("btn-hint").onclick = () => {
    if (hintsUsed >= L.hints.length) return;
    const li = document.createElement("li");
    li.innerHTML = esc(L.hints[hintsUsed++]).replace(/`([^`]+)`/g, "<code>$1</code>");
    $("hints").appendChild(li);
    $("hintcount").textContent = `${hintsUsed} of ${L.hints.length} used`;
    if (hintsUsed >= L.hints.length) $("btn-hint").disabled = true;
  };
  refresh();
})();
