package web

import (
	"html/template"
	"strconv"
)

// trackArt is each track's drawn illustration on the landing page: line art in the card's ink with
// the track's colour (class "a") on the part that matters. Presentation attributes only, so the
// strict CSP (no inline styles) holds.
var trackArt = map[string]template.HTML{
	// a helm wheel in a heptagon: Kubernetes itself
	"0-foundations": svg(`<polygon points="60,6 92,21 100,56 78,84 42,84 20,56 28,21" class="a-stroke" stroke-width="3"/>` +
		`<circle cx="60" cy="47" r="20" stroke-width="3"/><circle cx="60" cy="47" r="6" class="a"/>` +
		spokes()),
	// the control plane: API server, etcd, scheduler and controllers around a reconcile loop
	"1-kubernetes-internals": svg(`<rect x="38" y="8" width="44" height="18" rx="5" stroke-width="2.5"/><text x="60" y="21" text-anchor="middle">api</text>` +
		`<path d="M14 46 a7 4 0 0 1 28 0 v18 a7 4 0 0 1 -28 0 z M14 46 a14 4 0 0 0 28 0" stroke-width="2.5"/><text x="28" y="62" text-anchor="middle">etcd</text>` +
		`<rect x="78" y="44" width="34" height="24" rx="5" stroke-width="2.5"/><text x="95" y="60" text-anchor="middle">sched</text>` +
		`<path d="M48 26 L32 40 M72 26 L90 42" class="a-stroke" stroke-width="2.5" stroke-dasharray="4 4"/>` +
		`<path d="M44 76 Q60 88 76 76" class="a-stroke" stroke-width="2.5"/><path d="M72 72 L77 76 L71 79" class="a-stroke" stroke-width="2.5"/>`),
	// a GPU card: board, two fans, memory chips, edge connector
	"2-gpu-scheduling": svg(`<rect x="8" y="18" width="104" height="50" rx="6" stroke-width="3"/>` +
		`<circle cx="38" cy="43" r="16" stroke-width="2.5"/><circle cx="38" cy="43" r="4" class="a"/>` +
		`<circle cx="82" cy="43" r="16" stroke-width="2.5"/><circle cx="82" cy="43" r="4" class="a"/>` +
		fan(38) + fan(82) +
		`<path d="M20 68 v10 M28 68 v10 M36 68 v10 M44 68 v10 M52 68 v10 M60 68 v10" stroke-width="2.5"/>` +
		`<rect x="8" y="10" width="20" height="8" rx="2" class="a-stroke" stroke-width="2"/>`),
	// serving: a rack whose units feed a model's layers
	"3-serving-inference": svg(`<rect x="10" y="10" width="40" height="70" rx="5" stroke-width="3"/>` +
		`<path d="M16 26 h28 M16 42 h28 M16 58 h28" stroke-width="2"/><circle cx="40" cy="18" r="2.5" class="a"/><circle cx="40" cy="34" r="2.5" class="a"/><circle cx="40" cy="50" r="2.5" class="a"/>` +
		`<circle cx="72" cy="25" r="5" stroke-width="2.5"/><circle cx="72" cy="45" r="5" stroke-width="2.5"/><circle cx="72" cy="65" r="5" stroke-width="2.5"/>` +
		`<circle cx="102" cy="35" r="5" class="a"/><circle cx="102" cy="55" r="5" class="a"/>` +
		`<path d="M50 45 L67 25 M50 45 L67 45 M50 45 L67 65 M77 25 L97 35 M77 45 L97 35 M77 45 L97 55 M77 65 L97 55" stroke-width="1.6"/>`),
	// observability: a panel with a latency line and an alert threshold
	"4-observability": svg(`<rect x="8" y="10" width="104" height="70" rx="6" stroke-width="3"/>` +
		`<path d="M8 24 h104" stroke-width="2"/><circle cx="16" cy="17" r="2" class="a"/><circle cx="24" cy="17" r="2"/>` +
		`<path d="M16 66 L32 58 L44 62 L58 44 L70 50 L84 32 L104 38" class="a-stroke" stroke-width="3"/>` +
		`<path d="M16 40 h88" stroke-width="1.6" stroke-dasharray="3 4"/>`),
	// platform and cost: a quota split into teams' shares
	"5-platform": svg(`<rect x="10" y="14" width="100" height="16" rx="4" stroke-width="2.5"/><rect x="10" y="14" width="62" height="16" rx="4" class="a"/>` +
		`<rect x="10" y="40" width="100" height="16" rx="4" stroke-width="2.5"/><rect x="10" y="40" width="38" height="16" rx="4" class="a"/>` +
		`<rect x="10" y="66" width="100" height="16" rx="4" stroke-width="2.5"/><rect x="10" y="66" width="84" height="16" rx="4" class="a"/>`),
	// security: a shield with a lock
	"6-security": svg(`<path d="M60 6 L96 18 V44 C96 66 80 78 60 86 C40 78 24 66 24 44 V18 Z" stroke-width="3"/>` +
		`<rect x="46" y="42" width="28" height="22" rx="4" class="a"/><path d="M51 42 v-7 a9 9 0 0 1 18 0 v7" class="a-stroke" stroke-width="3"/>`),
	// distributed: GPU nodes in a ring, all-reduce links between them
	"7-distributed": svg(node(60, 14) + node(100, 46) + node(78, 80) + node(42, 80) + node(20, 46) +
		`<path d="M60 22 L92 44 M92 50 L80 72 M70 80 H50 M40 72 L28 50 M28 44 L52 20 M60 22 V72 M28 46 H92" class="a-stroke" stroke-width="2" stroke-dasharray="3 4"/>`),
}

func svg(body string) template.HTML {
	return template.HTML(`<svg class="track-art" viewBox="0 0 120 90" width="120" height="90" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + body + `</svg>`)
}

func spokes() string {
	out := ""
	for _, p := range [][4]string{{"60", "41", "60", "27"}, {"64.7", "43.3", "75.6", "34.5"}, {"65.8", "48.3", "79.5", "51.4"}, {"62.6", "52.4", "68.7", "65"}, {"57.4", "52.4", "51.3", "65"}, {"54.2", "48.3", "40.5", "51.4"}, {"55.3", "43.3", "44.4", "34.5"}} {
		out += `<path d="M` + p[0] + ` ` + p[1] + ` L` + p[2] + ` ` + p[3] + `" stroke-width="3"/>`
	}
	return out
}

func fan(cx int) string {
	x := itoa(cx)
	return `<path d="M` + x + ` 31 v8 M` + x + ` 47 v8 M` + itoa(cx-12) + ` 43 h8 M` + itoa(cx+4) + ` 43 h8" stroke-width="2"/>`
}

func node(x, y int) string {
	return `<rect x="` + itoa(x-9) + `" y="` + itoa(y-7) + `" width="18" height="14" rx="3" stroke-width="2.5"/><circle cx="` + itoa(x+4) + `" cy="` + itoa(y-2) + `" r="1.8" class="a"/>`
}

func itoa(n int) string { return strconv.Itoa(n) }
