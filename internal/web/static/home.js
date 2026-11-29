// Landing: the silicon wafer. On load a probe sweeps the die grid, passing each die until it reaches
// the labs: the failing die glows amber and the glass card beside it names that lab. Tap a lab die to
// move the card to it. The wafer's spectral sheen follows the light: your pointer and the scroll.
// Under prefers-reduced-motion the wafer is drawn once in its tested state.
(function () {
  const hero = document.getElementById("hero");
  const canvas = document.getElementById("wafer");
  const card = document.getElementById("dieCard");
  if (!hero || !canvas) return;
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const ctx = canvas.getContext("2d");
  const labs = card ? [...card.querySelectorAll(".die-lab")] : [];
  let W = 0, H = 0, dpr = 1, cx = 0, cy = 0, R = 0, d = 0;
  let dies = [], order = [], labDies = [], active = 0;
  let light = 0.6, lightTarget = 0.6, probe = still ? Infinity : -1, t0 = 0, raf = 0;

  function layout() {
    const r = hero.getBoundingClientRect();
    W = r.width; H = r.height; dpr = Math.min(2, devicePixelRatio || 1);
    canvas.width = Math.round(W * dpr); canvas.height = Math.round(H * dpr);
    const narrow = W < 1000;
    R = narrow ? Math.max(W * 0.78, 300) : Math.max(H * 0.64, 560);
    cx = narrow ? W * 0.62 : W * 0.9; cy = narrow ? H * 0.12 : H * 0.5;
    d = R / 8.6; // die pitch
    dies = [];
    const n = Math.ceil(R / d) + 1;
    for (let j = -n; j <= n; j++) for (let i = -n; i <= n; i++) {
      const x = cx + i * d, y = cy + j * d;
      const far = Math.max(Math.hypot(x - cx - d / 2, y - cy - d / 2), Math.hypot(x - cx + d / 2, y - cy + d / 2), Math.hypot(x - cx - d / 2, y - cy + d / 2), Math.hypot(x - cx + d / 2, y - cy - d / 2));
      if (far > R * 0.97) continue; // edge exclusion: only whole dies
      dies.push({ x, y, i, j, state: still ? 1 : 0 });
    }
    // probe order: serpentine rows, the way a wafer prober steps
    order = dies.map((_, k) => k).sort((a, b) => dies[a].j - dies[b].j || (dies[a].j % 2 ? dies[b].i - dies[a].i : dies[a].i - dies[b].i));
    // lab dies: visible dies on the wafer's left face, clear of the headline
    const h1 = hero.querySelector("h1"), top = h1 ? h1.getBoundingClientRect().top - r.top : H * 0.3;
    const visible = dies.filter((v) => v.x - d / 2 > (narrow ? W * 0.08 : W * 0.56) && v.x + d / 2 < W - 8 && v.y - d / 2 > (narrow ? 72 : H * 0.18) && v.y + d / 2 < (narrow ? top - 14 : H * 0.5));
    visible.sort((a, b) => a.x - b.x || a.y - b.y);
    labDies = labs.map((_, k) => visible[Math.min(visible.length - 1, Math.round((k + 0.6) * visible.length / (labs.length + 1.2)))]).filter(Boolean);
    labDies.forEach((v, k) => { v.lab = k; });
    place();
  }

  function roundRect(x, y, w, h, r) {
    ctx.beginPath(); ctx.moveTo(x + r, y); ctx.arcTo(x + w, y, x + w, y + h, r); ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r); ctx.arcTo(x, y, x + w, y, r); ctx.closePath();
  }

  function draw(now) {
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    // the wafer outline with its orientation notch
    const disc = () => { ctx.beginPath(); ctx.arc(cx, cy, R, 0, Math.PI * 2); ctx.moveTo(cx + 12, cy + R); ctx.arc(cx, cy + R, 12, 0, Math.PI, true); };
    ctx.save();
    disc(); ctx.fillStyle = "#151827"; ctx.fill("evenodd"); ctx.clip("evenodd");
    // thin-film iridescence: bands of colour across the whole face, turning with the light.
    // The conic centre sits far off the wafer so no singularity shows on its face.
    const a = light * Math.PI * 2;
    const ox = cx + Math.cos(a) * R * 2.4, oy = cy + Math.sin(a) * R * 2.4;
    const film = ctx.createConicGradient(a + Math.PI * 0.75, ox, oy);
    const stops = ["#2a2e44", "#8a7dff", "#4fd1c5", "#d9dde6", "#2a2e44", "#8a7dff", "#4fd1c5", "#2a2e44", "#d9dde6", "#8a7dff", "#2a2e44"];
    stops.forEach((c, k) => film.addColorStop(k / (stops.length - 1), c));
    ctx.globalAlpha = 0.92; ctx.fillStyle = film; ctx.fillRect(cx - R, cy - R, R * 2, R * 2); ctx.globalAlpha = 1;
    // polish: a soft specular falloff toward the far edge
    const spec = ctx.createRadialGradient(cx - R * 0.45, cy - R * 0.35, R * 0.05, cx, cy, R * 1.05);
    spec.addColorStop(0, "rgba(255,255,255,.18)"); spec.addColorStop(0.5, "rgba(10,11,16,.1)"); spec.addColorStop(1, "rgba(10,11,16,.55)");
    ctx.fillStyle = spec; ctx.fillRect(cx - R, cy - R, R * 2, R * 2);
    // the reticle: dark scribe lines between dies; untested dies sit dimmer until the probe passes
    const g = Math.max(2, d * 0.035);
    ctx.fillStyle = "rgba(10,11,16,.42)";
    for (const v of dies) {
      const x = v.x - d / 2, y = v.y - d / 2;
      ctx.fillRect(x, y, d, g); ctx.fillRect(x, y, g, d);
      if (!v.state) { ctx.fillStyle = "rgba(10,11,16,.55)"; ctx.fillRect(x + g, y + g, d - g, d - g); ctx.fillStyle = "rgba(10,11,16,.42)"; }
    }
    // lab dies: the selected one is the failing die, amber and breathing; others wait in a silver outline
    for (const v of labDies) {
      if (!v.state) continue;
      const x = v.x - d / 2 + g, y = v.y - d / 2 + g, s = d - g;
      roundRect(x, y, s, s, Math.max(2, d * 0.06));
      if (v.lab === active) {
        const pulse = still ? 1 : 0.88 + Math.sin(now / 650) * 0.12;
        ctx.fillStyle = `rgba(255,181,71,${0.95 * pulse})`; ctx.shadowColor = "rgba(255,181,71,.85)"; ctx.shadowBlur = 34 * pulse;
        ctx.fill(); ctx.shadowBlur = 0;
        ctx.lineWidth = 1.5; ctx.strokeStyle = "rgba(255,240,210,.9)"; ctx.stroke();
      } else {
        ctx.lineWidth = 2; ctx.strokeStyle = "rgba(240,243,250,.85)"; ctx.stroke();
      }
    }
    ctx.restore();
    // the rim: light raking across the polished bevel, brightest where the light comes from
    const rim = ctx.createLinearGradient(cx + Math.cos(a) * R, cy + Math.sin(a) * R, cx - Math.cos(a) * R, cy - Math.sin(a) * R);
    rim.addColorStop(0, "rgba(255,255,255,.95)"); rim.addColorStop(0.35, "rgba(217,221,230,.35)"); rim.addColorStop(1, "rgba(217,221,230,.12)");
    disc(); ctx.lineWidth = 2.5; ctx.strokeStyle = rim; ctx.stroke();
    // the hero's floor: the wafer fades into the cleanroom instead of being cut by the section edge
    ctx.globalCompositeOperation = "destination-out";
    const fade = ctx.createLinearGradient(0, H - 180, 0, H);
    fade.addColorStop(0, "rgba(0,0,0,0)"); fade.addColorStop(1, "rgba(0,0,0,1)");
    ctx.fillStyle = fade; ctx.fillRect(0, H - 180, W, 180);
    ctx.globalCompositeOperation = "source-over";
    // the probe head: a needle and its contact mark while it steps across the wafer
    if (probe >= 0 && probe < order.length) {
      const v = dies[order[Math.floor(probe)]];
      ctx.strokeStyle = "rgba(255,255,255,.95)"; ctx.lineWidth = 1.5;
      ctx.beginPath(); ctx.moveTo(v.x + d * 1.4, v.y - d * 1.6); ctx.lineTo(v.x, v.y); ctx.stroke();
      ctx.fillStyle = "#fff"; ctx.beginPath(); ctx.arc(v.x, v.y, 3, 0, Math.PI * 2); ctx.fill();
    }
  }

  // the glass card sits under the selected die and glides to the next one you tap
  function place() {
    if (!card) return;
    const v = labDies[active];
    if (!v || W < 1000) { card.classList.remove("is-anchored"); card.style.transform = ""; return; }
    const cw = card.offsetWidth, ch = card.offsetHeight;
    const x = Math.max(16, Math.min(W - cw - 16, v.x - d / 2 - cw * 0.2));
    const y = Math.max(80, Math.min(H - ch - 24, v.y + d / 2 + 14));
    card.classList.add("is-anchored");
    card.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
  }

  // the probe sweep: about 2.2 s across the whole wafer, easing out as it reaches the last rows
  function frame(now) {
    raf = 0;
    const t = (now - t0) / 2200;
    if (probe < order.length) {
      const k = Math.min(1, t), eased = 1 - Math.pow(1 - k, 2);
      const target = eased * order.length;
      while (probe + 1 <= target && probe + 1 < order.length) { probe++; dies[order[Math.floor(probe)]].state = 1; }
      if (k >= 1) { probe = order.length; dies.forEach((v) => (v.state = 1)); hero.classList.add("is-probed"); }
    }
    light += (lightTarget - light) * 0.12;
    draw(now);
    const amberVisible = labDies[active] && labDies[active].state;
    if (probe < order.length || Math.abs(lightTarget - light) > 0.001 || (amberVisible && visible && now - t0 < 12000)) raf = requestAnimationFrame(frame);
  }
  const kick = () => { if (!raf && !still) raf = requestAnimationFrame(frame); };

  let visible = true;
  function start() {
    layout();
    if (still) { draw(performance.now()); return; }
    t0 = performance.now();
    kick();
    hero.addEventListener("pointermove", (e) => {
      if (e.pointerType !== "mouse") return;
      lightTarget = 0.55 + (e.clientX / innerWidth - 0.5) * 0.35 + (e.clientY / innerHeight - 0.5) * 0.15; kick();
    });
    addEventListener("scroll", () => { lightTarget = 0.6 + Math.min(1, scrollY / H) * 0.3; kick(); }, { passive: true });
    new IntersectionObserver(([e]) => { visible = e.isIntersecting; if (visible) kick(); }).observe(hero);
  }

  // tap a lab die: the glass card moves to that lab
  function select(k) {
    if (k === active || !labs[k]) return;
    active = k;
    labs.forEach((el, i) => el.classList.toggle("is-hidden", i !== k));
    card.classList.remove("is-swapping"); void card.offsetWidth; card.classList.add("is-swapping");
    place();
    if (still) draw(performance.now()); else kick();
  }
  hero.addEventListener("click", (e) => {
    if (e.target.closest("a,button,input")) return;
    const r = hero.getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top;
    const hit = labDies.find((v) => Math.abs(v.x - x) < d / 2 && Math.abs(v.y - y) < d / 2);
    if (hit) select(hit.lab);
  });
  hero.addEventListener("pointermove", (e) => {
    const r = hero.getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top;
    hero.classList.toggle("on-die", labDies.some((v) => Math.abs(v.x - x) < d / 2 && Math.abs(v.y - y) < d / 2));
  });
  let rz = 0;
  addEventListener("resize", () => { clearTimeout(rz); rz = setTimeout(() => { layout(); dies.forEach((v) => (v.state = 1)); probe = order.length; draw(performance.now()); }, 150); });
  (document.fonts ? document.fonts.ready : Promise.resolve()).then(start);
})();

// Below the fold: the step cards, quotes and track cards rise once as they enter.
(function () {
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const panes = [...document.querySelectorAll("[data-reveal]")].filter((el) => el.getBoundingClientRect().top > innerHeight);
  const reveal = new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      reveal.unobserve(e.target);
      const el = e.target;
      el.classList.add("reveal-in");
      el.addEventListener("transitionend", function done(ev) {
        if (ev.target !== el || ev.propertyName !== "transform") return;
        el.removeEventListener("transitionend", done);
        el.classList.remove("reveal-armed", "reveal-in");
      });
    }
  }, { rootMargin: "0px 0px -12% 0px" });
  panes.forEach((el) => {
    const sibs = [...el.parentElement.children].filter((c) => c.hasAttribute("data-reveal"));
    const i = sibs.indexOf(el);
    if (sibs.length > 2 && i > 0) el.style.setProperty("--stagger", Math.min(i * 60, 240) + "ms");
    el.classList.add("reveal-armed");
    reveal.observe(el);
  });
})();
