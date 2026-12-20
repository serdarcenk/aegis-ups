'use strict';
const $ = (id) => document.getElementById(id);
const nf = (d) => new Intl.NumberFormat('tr-TR', { minimumFractionDigits: d, maximumFractionDigits: d });
const F = { 0: nf(0), 1: nf(1), 2: nf(2), 3: nf(3) };
const num = (v, d = 1) => (v == null || isNaN(v)) ? '—' : F[d].format(v);
const pad = (n) => String(n).padStart(2, '0');
const hhmm = (t) => { const d = new Date(t); return pad(d.getHours()) + ':' + pad(d.getMinutes()); };
const hhmmss = (t) => { const d = new Date(t); return hhmm(t) + ':' + pad(d.getSeconds()); };
const ddmm = (t) => { const d = new Date(t); return pad(d.getDate()) + '.' + pad(d.getMonth() + 1); };
function dur(sec) {
  sec = Math.max(0, Math.round(sec));
  if (sec < 60) return sec + ' sn';
  if (sec < 3600) return Math.floor(sec / 60) + ' dk ' + pad(sec % 60) + ' sn';
  return Math.floor(sec / 3600) + ' sa ' + pad(Math.floor(sec % 3600 / 60)) + ' dk';
}
function ago(t) {
  const s = (Date.now() - t) / 1000;
  if (s < 60) return 'az önce';
  if (s < 3600) return Math.floor(s / 60) + ' dk önce';
  const d = new Date(t), n = new Date();
  if (d.toDateString() === n.toDateString()) return hhmm(t);
  return ddmm(t) + ' ' + hhmm(t);
}

let S = null;          // son durum
let ring = [];         // 1 saatlik canlı örnekler
let lastOk = 0;
let metric = 'volt', range = '1h';
let hist = [], energy = [];

// ---------- canlı akış ----------
function connect() {
  const es = new EventSource('/api/stream');
  es.onmessage = (m) => {
    const s = JSON.parse(m.data);
    if (s.connected && s.lastOk && s.lastOk !== lastOk) {
      lastOk = s.lastOk;
      ring.push({ t: s.lastOk, in: s.inV, out: s.outV, load: s.load, w: s.w, hz: s.freq, cell: s.cellV, pack: s.packV, temp: s.temp, batt: s.onBattery, soc: s.soc });
      const cut = Date.now() - 3600e3;
      while (ring.length && ring[0].t < cut) ring.shift();
      if (range === '1h' && metric !== 'energy') drawChart();
    }
    const prevEvents = S && S.today ? JSON.stringify(S.today) + S.mode + S.beeper + S.connected : '';
    S = s;
    render();
    if (prevEvents !== JSON.stringify(s.today) + s.mode + s.beeper + s.connected) loadEvents();
  };
  es.onerror = () => {
    $('connText').textContent = 'servis yanıt vermiyor';
    $('connChip').className = 'chip bad';
    es.close();
    setTimeout(connect, 3000);
  };
}

// ---------- görüntüleme ----------
const MODES = {
  line: ['ŞEBEKE · ONLINE', 'line'], battery: ['AKÜDEN ÇALIŞIYOR', 'battery'], test: ['AKÜ TESTİ', 'test'],
  bypass: ['BYPASS', 'bypass'], fault: ['UPS ARIZA', 'fault'], offline: ['BAĞLANTI YOK', 'offline'],
};

function render() {
  const s = S;
  const [mt, mc] = MODES[s.mode] || MODES.offline;
  $('modeText').textContent = mt;
  $('mode').className = 'mode ' + mc;

  const chip = $('connChip');
  if (s.connected) {
    chip.className = 'chip ok';
    $('connText').textContent = `${s.port} · ${s.baud} · canlı`;
  } else {
    chip.className = 'chip bad';
    $('connText').textContent = s.busy ? 'port meşgul' : 'aranıyor…';
  }

  // banner
  const b = $('banner');
  if (s.onBattery && s.outageSince) {
    const el = (Date.now() - s.outageSince) / 1000;
    b.className = 'banner crit';
    b.innerHTML = `<b>ELEKTRİK KESİK</b><span>${dur(el)}</span><span>· aküden ${num(s.w, 0)} W</span><span>· tahmini kalan ${num(s.runtimeMin, 0)} dk</span><span>· ${num(s.outageWh, 1)} Wh harcandı</span>`;
  } else if (!s.connected) {
    b.className = 'banner warn';
    b.innerHTML = s.busy
      ? `<b>PORT MEŞGUL</b><span>UPS'in bağlı olduğu seri portu başka bir program kullanıyor. ViewPower servisini durdur (Win+R → services.msc) ve UPSilon'u kapat; AEGIS kendiliğinden bağlanır.</span>`
      : `<b>UPS ARANIYOR</b><span>${esc(s.commError || 'Seri portlar taranıyor…')}</span>`;
  } else if (s.fault) {
    b.className = 'banner crit'; b.innerHTML = '<b>UPS ARIZA</b><span>UPS arıza biti etkin. Cihazın ön panelini kontrol et.</span>';
  } else {
    b.className = 'banner hidden';
  }

  renderFlow(s);
  renderBattery(s);
  renderKpis(s);
  renderUps(s);
  renderProtect(s);
  $('footL').textContent = `AEGIS ${s.version} · ${s.settings.port === 'auto' ? 'otomatik port' : s.settings.port} · ${num(s.settings.pollSeconds, 0)} sn aralık`;
  $('footR').textContent = 'çalışma süresi ' + dur((Date.now() - s.startedAt) / 1000);
}

function esc(t) { return String(t).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c])); }

function setCls(id, c) { $(id).setAttribute('class', c); }

function renderFlow(s) {
  const on = s.connected;
  const batt = on && s.onBattery;
  const test = on && s.mode === 'test';
  setCls('lnGrid', 'ln ' + (!on ? '' : batt ? 'dead' : 'on'));
  setCls('ndGrid', 'node ' + (!on ? '' : batt ? 'dead' : 'on'));
  setCls('lnOut', 'ln ' + (on ? (batt || test ? 'batt' : 'on') : ''));
  setCls('ndPC', 'node ' + (on ? (batt || test ? 'batt' : 'on') : ''));
  setCls('lnBatt', 'ln ' + (on ? (batt || test ? 'batt' : 'charge') : ''));
  setCls('ndBatt', 'node ' + (on ? (batt || test ? 'batt' : 'charge') : ''));
  setCls('dcBus', 'bus' + (batt || test ? ' batt' : ''));
  $('vGridV').textContent = on ? (batt ? 'KESİK' : num(s.inV, 1) + ' V') : '— V';
  $('vGridHz').textContent = on && !batt ? num(s.freq, 1) + ' Hz' : '';
  $('vLoad').textContent = on ? num(s.load, 0) + '%' : '—';
  $('vTemp').textContent = on ? `yük · ${num(s.temp, 0)} °C` : '';
  $('vW').textContent = on ? '~' + num(s.w, 0) + ' W' : '— W';
  $('vOutV').textContent = on ? num(s.outV, 1) + ' V çıkış' : '';
  $('vPack').textContent = on ? num(s.packV, 1) + ' V' : '— V';
  $('vBattState').textContent = !on ? '' : batt ? 'deşarj' : test ? 'test' : s.soc >= 99 ? 'float şarj · dolu' : 'şarj oluyor';
  $('flowSub').textContent = on ? `${num(s.inV, 1)} V → ${num(s.outV, 1)} V · %${num(s.load, 0)} yük` : '—';
  flowState = { on, batt: batt || test, load: s.load };
}

// akış parçacıkları
let flowState = { on: false, batt: false, load: 0 };
const particles = [];
function initParticles() {
  const g = $('particles');
  const defs = [['lnGrid', 0], ['lnOut', 1], ['lnBatt', 2]];
  for (const [id, k] of defs) {
    const p = $(id);
    const L = p.getTotalLength();
    for (let i = 0; i < 4; i++) {
      const c = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
      c.setAttribute('r', 4);
      g.appendChild(c);
      particles.push({ c, p, L, k, off: i / 4 });
    }
  }
  let t0 = performance.now();
  const step = (t) => {
    const dt = (t - t0) / 1000; t0 = t;
    const fs = flowState;
    const speed = 0.25 + Math.min(fs.load, 100) / 100 * 0.9;
    for (const q of particles) {
      let visible = false, color = '#38d6f5', dir = 1, sp = speed;
      if (fs.on) {
        if (q.k === 0) { visible = !fs.batt; }
        if (q.k === 1) { visible = true; color = fs.batt ? '#f5a524' : '#38d6f5'; }
        if (q.k === 2) { visible = true; color = fs.batt ? '#f5a524' : '#25c98c'; dir = fs.batt ? -1 : 1; sp = fs.batt ? speed : 0.12; }
      }
      q.off = (q.off + dir * sp * dt + 1) % 1;
      const pt = q.p.getPointAtLength(q.off * q.L);
      q.c.setAttribute('cx', pt.x); q.c.setAttribute('cy', pt.y);
      q.c.setAttribute('fill', color);
      q.c.style.opacity = visible ? (0.35 + 0.65 * Math.sin(q.off * Math.PI)) : 0;
      q.c.style.filter = `drop-shadow(0 0 6px ${color})`;
    }
    requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

function renderBattery(s) {
  const on = s.connected;
  const soc = on ? s.soc : 0;
  const C = 2 * Math.PI * 82;
  const ringEl = $('socRing');
  ringEl.setAttribute('stroke-dashoffset', C * (1 - soc / 100));
  const col = soc > 60 ? 'var(--green)' : soc > 30 ? 'var(--amber)' : 'var(--red)';
  ringEl.style.stroke = col; ringEl.style.color = col;
  $('socVal').textContent = on ? num(s.soc, 0) : '—';
  $('bRuntime').textContent = on ? '~' + num(s.runtimeMin, 0) + ' dk' : '—';
  $('bPack').textContent = on ? num(s.packV, 2) + ' V' : '—';
  $('bCell').textContent = on ? num(s.cellV, 3) + ' V' : '—';
  $('bState').textContent = !on ? '—' : s.onBattery ? 'Deşarj' : s.mode === 'test' ? 'Test' : s.soc >= 99 ? 'Float · dolu' : 'Şarj oluyor';
}

function renderKpis(s) {
  const st = s.settings, tl = st.tariffTL > 0;
  $('kW').textContent = s.connected ? num(s.w, 0) : '—';
  $('kWs').textContent = s.connected ? `%${num(s.load, 0)} yük · ${num(st.ratedW, 0)} W nominal üzerinden` : '—';
  $('kToday').textContent = num(s.todayWh / 1000, 2);
  $('kTodayS').textContent = tl ? `≈ ${num(s.todayWh / 1000 * st.tariffTL, 2)} TL` : 'tarife girilmedi (ayarlar)';
  $('kMonth').textContent = num(s.monthWh / 1000, 1);
  const d = new Date(), days = new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate();
  const frac = (d.getDate() - 1 + (d.getHours() * 60 + d.getMinutes()) / 1440) / days;
  const proj = frac > 0.02 ? s.monthWh / frac / 1000 : null;
  $('kMonthS').textContent = (tl ? `≈ ${num(s.monthWh / 1000 * st.tariffTL, 0)} TL · ` : '') + (proj ? `ay sonu ~${num(proj, 0)} kWh` : 'veri birikiyor');
  const t = s.today;
  $('kOut').textContent = t.outages;
  $('kOutS').textContent = `${t.outages ? dur(t.outageSec) + ' toplam · ' : ''}${t.sags} düşük / ${t.swells} yüksek gerilim`;
  $('kVr').textContent = t.inMin ? `${num(t.inMin, 0)}–${num(t.inMax, 0)}` : '—';
  $('kVrS').textContent = t.freqMin ? `frekans ${num(t.freqMin, 1)}–${num(t.freqMax, 1)} Hz` : '—';
}

const BITS = [
  ['onBattery', 'Şebeke kesik', 'bad'], ['battLow', 'Akü zayıf', 'bad'], ['bypass', 'Bypass', ''], ['fault', 'UPS arıza', 'bad'],
  ['testing', 'Test sürüyor', ''], ['shutdownActive', 'Kapanma sayımı', 'bad'], ['beeper', 'Uyarı sesi açık', 'good'], ['standbyType', 'Hat-etkileşimli tip', ''],
];
function renderUps(s) {
  $('bits').innerHTML = BITS.map(([k, l, c]) => `<div class="bit ${s[k] ? 'on ' + c : ''}"><span class="led"></span>${l}</div>`).join('');
  $('beepState').textContent = s.connected ? (s.beeper ? 'AÇIK' : 'KAPALI') : '—';
  $('upsFw').textContent = s.firmware ? 'firmware ' + s.firmware : '—';
  const n = s.nominal || {};
  const rows = [
    ['Protokol', 'Megatec Q1'],
    ['Port', s.connected ? `${s.port} · ${s.baud} baud` : '—'],
    ['Nominal giriş', n.V ? `${num(n.V, 0)} V · ${num(n.Hz, 0)} Hz` : '—'],
    ['Nominal akım', n.A ? `${num(n.A, 0)} A` : '—'],
    ['Akü nominal', n.BattV ? `${num(n.BattV, 0)} V` : '—'],
    ['Durum bitleri', s.bits || '—'],
  ];
  $('upsInfo').innerHTML = rows.map(([a, b]) => `<dt>${a}</dt><dd>${esc(b)}</dd>`).join('');
  $('btnTest').disabled = !s.connected || s.onBattery || s.mode === 'test';
  $('btnBeep').disabled = !s.connected;
}

const ACT = { hibernate: 'Hazırda bekletme', shutdown: 'Kapatma', warn: 'Sadece uyarı' };
function renderProtect(s) {
  const st = s.settings;
  $('protSub').textContent = st.protectEnabled ? ACT[st.protectAction] : 'kapalı';
  $('prot').innerHTML = `
    <div class="state ${st.protectEnabled ? 'on' : 'off'}">${st.protectEnabled ? 'DEVREDE' : 'KAPALI'}</div>
    <div class="row"><span>Eylem</span><span>${ACT[st.protectAction]}</span></div>
    <div class="row"><span>Kesinti süresi</span><span>${num(st.protectMinutes, 1)} dk</span></div>
    <div class="row"><span>Kapasite eşiği</span><span>%${num(st.protectCapacity, 0)}</span></div>
    <div class="row"><span>Geri sayım</span><span>${st.protectCountdown} sn</span></div>`;
  const ov = $('overlay');
  if (s.protect && s.protect.active) {
    ov.classList.remove('hidden');
    $('ovCount').textContent = Math.max(0, Math.ceil((s.protect.deadline - Date.now()) / 1000));
    $('ovAct').textContent = ACT[s.protect.action] || s.protect.action;
    $('ovReason').textContent = s.protect.reason;
  } else ov.classList.add('hidden');
}

// ---------- olaylar ----------
let evFilter = 'all', evCache = [];
const EVGROUP = { outage: 'power', protect_arm: 'power', protect_exec: 'power', protect_cancel: 'power', battlow: 'power', sag: 'grid', swell: 'grid', freq: 'grid' };
async function loadEvents() {
  try { evCache = await (await fetch('/api/events?limit=300')).json(); } catch { return; }
  renderEvents();
}
function renderEvents() {
  const ul = $('events');
  let list = evCache.filter((e) => evFilter === 'all' || (EVGROUP[e.type] || 'sys') === evFilter);
  let html = '';
  if (S && S.onBattery && S.outageSince && (evFilter === 'all' || evFilter === 'power')) {
    html += `<li class="crit"><span class="bar"></span><div><div class="t1">Elektrik kesintisi sürüyor</div><div class="t2">${dur((Date.now() - S.outageSince) / 1000)} · ${num(S.outageWh, 1)} Wh</div></div><div class="tm live">ŞİMDİ</div></li>`;
  }
  html += list.slice(0, 150).map((e) => `<li class="${e.level}"><span class="bar"></span><div><div class="t1">${esc(e.title)}</div>${e.detail ? `<div class="t2">${esc(e.detail)}</div>` : ''}</div><div class="tm">${ago(e.t)}</div></li>`).join('');
  ul.innerHTML = html || '<div class="empty">Henüz olay yok. Kesintiler, gerilim dalgalanmaları ve sistem olayları burada birikecek.</div>';
}

// ---------- akü testleri ----------
async function loadTests() {
  let t = [];
  try { t = await (await fetch('/api/tests')).json(); } catch { return; }
  if (!t.length) { $('tests').innerHTML = '<div class="empty">Henüz test yok. İlk test, sonraki testlerin kıyas noktası olacak.</div>'; return; }
  $('tests').innerHTML = `<table><tr><th>TARİH</th><th>HÜCRE ÖNCE</th><th>EN DÜŞÜK</th><th>DÜŞÜŞ</th><th>YÜK</th><th>NOT</th></tr>` +
    t.slice().reverse().map((r) => `<tr><td>${ddmm(r.t)} ${hhmm(r.t)}</td><td>${num(r.preCell, 3)} V</td><td>${num(r.minCell, 3)} V</td><td>${num(r.dropMV, 0)} mV</td><td>%${num(r.load, 0)}</td><td style="color:var(--muted)">${esc(r.note || '')}</td></tr>`).join('') + '</table>';
}

// ---------- grafik ----------
const COL = { cyan: '#38d6f5', green: '#25c98c', amber: '#f5a524', violet: '#a78bfa', red: '#ff4d5e', text: '#dbe6f3' };
function seriesFor() {
  const live = range === '1h';
  const src = live ? ring : hist;
  const cells = S ? S.settings.cells : 12;
  const T = src.map((r) => r.t);
  const battMask = src.map((r) => live ? r.batt : r.battSec > 5);
  const g = (k) => src.map((r) => r[k]);
  const inV = src.map((r) => (live ? !r.batt : r.in > 50) ? r.in : null);
  const hz = src.map((r) => (live ? !r.batt : r.in > 50) ? r.hz : null);
  switch (metric) {
    case 'volt': return { T, battMask, unit: 'V', d: 1, lines: [
      { name: 'Giriş', color: COL.cyan, v: inV, band: live ? null : [g('inMin').map((x) => x || null), g('inMax').map((x) => x || null)] },
      { name: 'Çıkış', color: COL.green, v: g('out') }],
      thr: S ? [[S.settings.vLow, 'alt eşik'], [S.settings.vHigh, 'üst eşik']] : [] };
    case 'power': return { T, battMask, unit: 'W', d: 0, lines: [{ name: 'Güç (tahmini)', color: COL.amber, v: g('w'), fill: true }], extra: g('load') };
    case 'batt': return { T, battMask, unit: 'V', d: 2, lines: [
      { name: 'Akü paketi', color: COL.violet, v: src.map((r) => r.cell * cells) },
      { name: 'Kapasite % (sağ eksen)', color: COL.green, v: g('soc'), right: true, dash: true }] };
    case 'freq': return { T, battMask, unit: 'Hz', d: 2, lines: [{ name: 'Frekans', color: COL.cyan, v: hz, band: live ? null : [g('hzMin').map((x) => x || null), g('hzMax').map((x) => x || null)] }] };
    case 'temp': return { T, battMask, unit: '°C', d: 1, lines: [{ name: 'UPS sıcaklığı', color: COL.red, v: g('temp') }] };
  }
}

let chartGeom = null;
function drawChart() {
  const cv = $('chart');
  const dpr = window.devicePixelRatio || 1;
  const W = cv.clientWidth, H = cv.clientHeight;
  if (cv.width !== W * dpr) { cv.width = W * dpr; cv.height = H * dpr; }
  const ctx = cv.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, W, H);
  ctx.font = '11px Bahnschrift, "Segoe UI", sans-serif';
  if (metric === 'energy') return drawEnergy(ctx, W, H);
  const sr = seriesFor();
  const L = 52, R = sr.lines.some((l) => l.right) ? 44 : 14, Tp = 12, B = 26;
  const pw = W - L - R, ph = H - Tp - B;
  $('legend').innerHTML = sr.lines.map((l) => `<span><i style="background:${l.color}"></i>${l.name}</span>`).join('') +
    (sr.thr ? sr.thr.map(([v, n]) => `<span><i style="background:${COL.amber};opacity:.6"></i>${n} ${num(v, 0)} V</span>`).join('') : '') +
    `<span><i style="background:rgba(255,77,94,.5)"></i>aküden çalışma</span>`;
  if (sr.T.length < 2) {
    ctx.fillStyle = '#4c5d76'; ctx.textAlign = 'center';
    ctx.fillText(range === '1h' ? 'Veri toplanıyor…' : 'Bu aralık için henüz kayıt yok (dakikalık kayıtlar birikiyor).', W / 2, H / 2);
    chartGeom = null; return;
  }
  const now = Date.now();
  const span = { '1h': 3600e3, '24h': 86400e3, '7d': 7 * 86400e3, '30d': 30 * 86400e3 }[range];
  const t0 = range === '1h' ? Math.max(now - span, sr.T[0]) : now - span, t1 = now;
  const x = (t) => L + (t - t0) / (t1 - t0) * pw;
  let lo = Infinity, hi = -Infinity;
  for (const l of sr.lines) {
    if (l.right) continue;
    const arrs = [l.v].concat(l.band || []);
    for (const a of arrs) for (let i = 0; i < a.length; i++) { const v = a[i]; if (v != null && !isNaN(v) && sr.T[i] >= t0) { lo = Math.min(lo, v); hi = Math.max(hi, v); } }
  }
  if (sr.thr) for (const [v] of sr.thr) { if (v > lo - 15 && v < hi + 15) { lo = Math.min(lo, v); hi = Math.max(hi, v); } }
  if (!isFinite(lo)) { lo = 0; hi = 1; }
  if (metric === 'power') lo = 0;
  const padv = (hi - lo) * 0.12 || Math.max(Math.abs(hi) * 0.02, 0.5);
  lo -= padv; hi += padv; if (metric === 'power') lo = 0;
  const y = (v) => Tp + (1 - (v - lo) / (hi - lo)) * ph;
  const yr = (v) => Tp + (1 - v / 100) * ph;

  // aküden çalışma şeritleri
  ctx.fillStyle = 'rgba(255,77,94,.14)';
  for (let i = 0; i < sr.T.length; i++) if (sr.battMask[i]) {
    const xa = x(sr.T[i]), xb = i + 1 < sr.T.length ? x(sr.T[i + 1]) : xa + 3;
    ctx.fillRect(xa, Tp, Math.max(2, xb - xa), ph);
  }
  // ızgara
  ctx.strokeStyle = 'rgba(120,170,230,.09)'; ctx.lineWidth = 1; ctx.fillStyle = '#7d8fa8'; ctx.textAlign = 'right';
  for (let k = 0; k <= 4; k++) {
    const v = lo + (hi - lo) * k / 4, yy = Math.round(y(v)) + .5;
    ctx.beginPath(); ctx.moveTo(L, yy); ctx.lineTo(L + pw, yy); ctx.stroke();
    ctx.fillText(num(v, sr.d > 1 && hi - lo < 2 ? 2 : sr.d === 0 ? 0 : 1), L - 8, yy + 4);
  }
  if (sr.lines.some((l) => l.right)) { ctx.textAlign = 'left'; for (let k = 0; k <= 4; k++) ctx.fillText('%' + k * 25, L + pw + 8, yr(k * 25) + 4); }
  ctx.textAlign = 'center';
  const ticks = 6;
  for (let k = 0; k <= ticks; k++) {
    const t = t0 + (t1 - t0) * k / ticks, xx = Math.round(x(t)) + .5;
    ctx.beginPath(); ctx.moveTo(xx, Tp); ctx.lineTo(xx, Tp + ph); ctx.stroke();
    ctx.fillText(range === '7d' || range === '30d' ? ddmm(t) + (range === '7d' ? ' ' + hhmm(t) : '') : (t1 - t0 < 15 * 60e3 ? hhmmss(t) : hhmm(t)), xx, H - 8);
  }
  // eşikler
  if (sr.thr) { ctx.setLineDash([5, 5]); ctx.strokeStyle = 'rgba(245,165,36,.55)'; for (const [v] of sr.thr) if (v >= lo && v <= hi) { ctx.beginPath(); ctx.moveTo(L, y(v)); ctx.lineTo(L + pw, y(v)); ctx.stroke(); } ctx.setLineDash([]); }
  // bantlar ve çizgiler
  for (const l of sr.lines) {
    const Y = l.right ? yr : y;
    if (l.band) {
      ctx.fillStyle = hexA(l.color, .14); ctx.beginPath(); let started = false; const pts = [];
      for (let i = 0; i < sr.T.length; i++) { const a = l.band[0][i], b2 = l.band[1][i]; if (a == null || b2 == null) continue; pts.push([x(sr.T[i]), Y(a), Y(b2)]); }
      pts.forEach((p, i) => i ? ctx.lineTo(p[0], p[2]) : ctx.moveTo(p[0], p[2]));
      for (let i = pts.length - 1; i >= 0; i--) ctx.lineTo(pts[i][0], pts[i][1]);
      if (pts.length) { ctx.closePath(); ctx.fill(); }
      started = started;
    }
    ctx.strokeStyle = l.color; ctx.lineWidth = 1.8; ctx.setLineDash(l.dash ? [6, 4] : []);
    ctx.beginPath(); let pen = false, lastX = null, lastT = null;
    const gap = range === '1h' ? 15e3 : { '24h': 6e5, '7d': 36e5, '30d': 3 * 36e5 }[range];
    for (let i = 0; i < sr.T.length; i++) {
      const v = l.v[i]; if (v == null || isNaN(v) || sr.T[i] < t0) { pen = false; continue; }
      const xx = x(sr.T[i]), yy = Y(v);
      if (!pen || (lastT && sr.T[i] - lastT > gap)) ctx.moveTo(xx, yy); else ctx.lineTo(xx, yy);
      pen = true; lastX = xx; lastT = sr.T[i];
    }
    ctx.stroke(); ctx.setLineDash([]);
    if (l.fill && lastX != null) {
      const grd = ctx.createLinearGradient(0, Tp, 0, Tp + ph); grd.addColorStop(0, hexA(l.color, .22)); grd.addColorStop(1, hexA(l.color, 0));
      ctx.lineTo(lastX, Tp + ph); ctx.lineTo(x(Math.max(sr.T[0], t0)), Tp + ph); ctx.closePath(); ctx.fillStyle = grd; ctx.fill();
    }
  }
  chartGeom = { sr, x, t0, t1, L, pw, Tp, ph, y, yr };
}

function drawEnergy(ctx, W, H) {
  const L = 52, R = 14, Tp = 12, B = 26, pw = W - L - R, ph = H - Tp - B;
  const tl = S && S.settings.tariffTL > 0 ? S.settings.tariffTL : 0;
  $('legend').innerHTML = `<span><i style="background:${COL.amber}"></i>Günlük tüketim (kWh, tahmini)</span>` + (tl ? `<span>tarife ${num(tl, 2)} TL/kWh</span>` : '');
  if (!energy.length) { chartGeom = null; return; }
  const hi = Math.max(0.1, ...energy.map((d) => d.wh / 1000)) * 1.15;
  const bw = pw / energy.length;
  ctx.strokeStyle = 'rgba(120,170,230,.09)'; ctx.fillStyle = '#7d8fa8'; ctx.textAlign = 'right';
  for (let k = 0; k <= 4; k++) { const v = hi * k / 4, yy = Tp + (1 - k / 4) * ph; ctx.beginPath(); ctx.moveTo(L, yy); ctx.lineTo(L + pw, yy); ctx.stroke(); ctx.fillText(num(v, 1), L - 8, yy + 4); }
  ctx.textAlign = 'center';
  energy.forEach((d, i) => {
    const v = d.wh / 1000, bh = v / hi * ph, xx = L + i * bw;
    const grd = ctx.createLinearGradient(0, Tp + ph - bh, 0, Tp + ph); grd.addColorStop(0, COL.amber); grd.addColorStop(1, hexA(COL.amber, .25));
    ctx.fillStyle = grd; ctx.fillRect(xx + bw * .18, Tp + ph - bh, bw * .64, bh);
    if (d.battSec > 0) { ctx.fillStyle = COL.red; ctx.fillRect(xx + bw * .18, Tp + ph + 2, bw * .64, 3); }
    if (i % Math.ceil(energy.length / 10) === 0) { ctx.fillStyle = '#7d8fa8'; ctx.fillText(d.day.slice(8) + '.' + d.day.slice(5, 7), xx + bw / 2, H - 8); }
  });
  chartGeom = { energy: true, L, pw, bw, tl };
}

function hexA(h, a) { const n = parseInt(h.slice(1), 16); return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`; }

function hover(ev) {
  const tip = $('tip');
  if (!chartGeom) { tip.classList.add('hidden'); return; }
  const r = $('chart').getBoundingClientRect(), mx = ev.clientX - r.left;
  const g = chartGeom;
  if (g.energy) {
    const i = Math.floor((mx - g.L) / g.bw); const d = energy[i];
    if (!d) { tip.classList.add('hidden'); return; }
    tip.innerHTML = `<b>${d.day.split('-').reverse().join('.')}</b>${num(d.wh / 1000, 2)} kWh${g.tl ? ` · ${num(d.wh / 1000 * g.tl, 2)} TL` : ''}${d.battSec > 0 ? `<br>aküde ${dur(d.battSec)}` : ''}`;
  } else {
    if (mx < g.L || mx > g.L + g.pw) { tip.classList.add('hidden'); return; }
    const t = g.t0 + (mx - g.L) / g.pw * (g.t1 - g.t0);
    let bi = -1, bd = Infinity; g.sr.T.forEach((tt, i) => { const d = Math.abs(tt - t); if (d < bd) { bd = d; bi = i; } });
    if (bi < 0) return;
    const tt = g.sr.T[bi];
    let html = `<b>${range === '1h' ? hhmmss(tt) : ddmm(tt) + ' ' + hhmm(tt)}${g.sr.battMask[bi] ? ' · AKÜDE' : ''}</b>`;
    for (const l of g.sr.lines) { const v = l.v[bi]; html += `<span style="color:${l.color}">●</span> ${l.name}: ${v == null ? '—' : num(v, l.right ? 0 : g.sr.d)}${l.right ? '' : ' ' + g.sr.unit}<br>`; }
    if (g.sr.extra) html += `yük: %${num(g.sr.extra[bi], 0)}`;
    tip.innerHTML = html;
  }
  tip.classList.remove('hidden');
  const tw = tip.offsetWidth;
  tip.style.left = Math.min(Math.max(mx + 14, 0), r.width - tw - 4) + 'px';
  tip.style.top = '10px';
}

async function loadHistory() {
  if (metric === 'energy') {
    try { energy = await (await fetch('/api/energy?days=30')).json(); } catch {}
  } else if (range !== '1h') {
    try { hist = await (await fetch('/api/history?range=' + range)).json() || []; } catch {}
  }
  drawChart();
}

// ---------- komutlar ----------
function toast(msg, err) {
  const t = $('toast'); t.textContent = msg; t.className = 'toast' + (err ? ' err' : '');
  clearTimeout(toast.h); toast.h = setTimeout(() => t.classList.add('hidden'), 4500);
}
async function cmd(c) {
  try {
    const r = await (await fetch('/api/cmd?c=' + c, { method: 'POST' })).json();
    if (!r.ok) toast(r.error || 'Komut başarısız', true);
    return r.ok;
  } catch { toast('Servise ulaşılamadı', true); }
}

// ---------- ayarlar ----------
const NUMS = ['baud', 'pollSeconds', 'ratedW', 'batteryAh', 'batteryStrings', 'cells', 'chargeHours', 'tariffTL', 'vLow', 'vHigh', 'freqDev', 'protectMinutes', 'protectCapacity', 'protectCountdown'];
function openSettings(focusProt) {
  const f = $('setForm'), s = S ? S.settings : null;
  if (s) for (const el of f.elements) { if (!el.name) continue; if (el.type === 'checkbox') el.checked = !!s[el.name]; else el.value = s[el.name]; }
  $('saveMsg').textContent = '';
  $('drawer').classList.remove('hidden');
  if (focusProt) $('fsProt').scrollIntoView({ behavior: 'smooth' });
}

// ---------- başlat ----------
function init() {
  setInterval(() => { $('clock').textContent = hhmmss(Date.now()); if (S && (S.onBattery || (S.protect && S.protect.active))) render(); }, 1000);
  $('clock').textContent = hhmmss(Date.now());
  initParticles();
  // halka işaretleri
  const tk = $('ticks'); let h = '';
  for (let i = 0; i < 40; i++) { const a = i / 40 * 2 * Math.PI, r1 = 95, r2 = i % 5 ? 98 : 101; h += `<line x1="${100 + r1 * Math.cos(a)}" y1="${100 + r1 * Math.sin(a)}" x2="${100 + r2 * Math.cos(a)}" y2="${100 + r2 * Math.sin(a)}" stroke="rgba(120,170,230,${i % 5 ? .15 : .35})" stroke-width="1.2"/>`; }
  tk.innerHTML = h;

  $('metricTabs').onclick = (e) => { const b = e.target.closest('button'); if (!b) return; metric = b.dataset.m; [...$('metricTabs').children].forEach((x) => x.classList.toggle('on', x === b)); $('rangeTabs').style.opacity = metric === 'energy' ? .35 : 1; loadHistory(); };
  $('rangeTabs').onclick = (e) => { const b = e.target.closest('button'); if (!b || metric === 'energy') return; range = b.dataset.r; [...$('rangeTabs').children].forEach((x) => x.classList.toggle('on', x === b)); loadHistory(); };
  $('evTabs').onclick = (e) => { const b = e.target.closest('button'); if (!b) return; evFilter = b.dataset.f; [...$('evTabs').children].forEach((x) => x.classList.toggle('on', x === b)); renderEvents(); };
  $('chart').addEventListener('mousemove', hover);
  $('chart').addEventListener('mouseleave', () => $('tip').classList.add('hidden'));
  window.addEventListener('resize', drawChart);

  $('btnTest').onclick = async () => {
    if (!confirm('UPS 10 saniyeliğine aküden çalışacak (bilgisayar etkilenmez). Akü testi başlatılsın mı?')) return;
    if (await cmd('test')) { toast('Akü testi başladı, sonuç birkaç saniye içinde gelecek.'); setTimeout(loadTests, 20000); setTimeout(loadTests, 45000); }
  };
  $('btnBeep').onclick = async () => {
    const st = S && S.beeper ? 'kapatılsın' : 'açılsın';
    if (!confirm(`UPS uyarı sesi ${st} mı?`)) return;
    if (await cmd('beeper')) toast('Komut gönderildi; durum birkaç saniye içinde güncellenecek.');
  };
  $('btnCancelProt').onclick = () => cmd('cancelprotect');
  $('btnSettings').onclick = () => openSettings(false);
  $('btnProtEdit').onclick = () => openSettings(true);
  $('btnClose').onclick = () => $('drawer').classList.add('hidden');
  $('drawer').onclick = (e) => { if (e.target.id === 'drawer') $('drawer').classList.add('hidden'); };
  $('setForm').onsubmit = async (e) => {
    e.preventDefault();
    const f = e.target, s = Object.assign({}, S.settings);
    for (const el of f.elements) {
      if (!el.name) continue;
      if (el.type === 'checkbox') s[el.name] = el.checked;
      else if (NUMS.includes(el.name)) s[el.name] = parseFloat(String(el.value).replace(',', '.')) || 0;
      else s[el.name] = el.value.trim();
    }
    try {
      const r = await fetch('/api/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(s) });
      if (!r.ok) throw new Error(await r.text());
      $('saveMsg').textContent = 'Kaydedildi ✓';
      setTimeout(() => $('drawer').classList.add('hidden'), 700);
    } catch (err) { $('saveMsg').textContent = 'Hata: ' + err.message; }
  };

  fetch('/api/ring').then((r) => r.json()).then((d) => { ring = (d || []).map((x) => ({ ...x })); drawChart(); });
  loadEvents(); loadTests();
  setInterval(loadEvents, 15000);
  setInterval(loadTests, 60000);
  setInterval(() => { if (range !== '1h' || metric === 'energy') loadHistory(); }, 60000);
  connect();
}
init();
