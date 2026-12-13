const MONTHS_ID = [
  'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
  'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'
];

const state = {
  logsMap: new Map(),
  cycles: [],
  prediction: {
    average_cycle_length: 28,
    average_period_days: 5,
    predicted_period_days: [],
    fertile_window_days: [],
    ovulation_day: ''
  },
  settings: {
    display_name: 'Sayang',
    default_cycle_length: 28,
    default_period_days: 5
  },
  viewDate: new Date(),
  selectedFlow: 'sedang',
  selectedSymptoms: new Set(),
  deferredInstallPrompt: null
};

const todayStr = formatDate(new Date());

// DOM elements
const greetingText = document.getElementById('greetingText');
const todayLabel = document.getElementById('todayLabel');
const statusBadge = document.getElementById('statusBadge');
const statusHeadline = document.getElementById('statusHeadline');
const statusSub = document.getElementById('statusSub');
const avgCycleVal = document.getElementById('avgCycleVal');
const avgPeriodVal = document.getElementById('avgPeriodVal');
const quickLogBtn = document.getElementById('quickLogBtn');

const calendarMonthLabel = document.getElementById('calendarMonthLabel');
const calendarGrid = document.getElementById('calendarGrid');
const historyList = document.getElementById('historyList');

const logModal = document.getElementById('logModal');
const modalDateTitle = document.getElementById('modalDateTitle');
const logDateInput = document.getElementById('logDateInput');
const isPeriodInput = document.getElementById('isPeriodInput');
const flowSection = document.getElementById('flowSection');
const noteInput = document.getElementById('noteInput');
const deleteLogBtn = document.getElementById('deleteLogBtn');
const toastEl = document.getElementById('toast');
const installBtn = document.getElementById('installBtn');

function formatDate(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function formatReadableDate(dateStr) {
  const [y, m, d] = dateStr.split('-').map(Number);
  return `${d} ${MONTHS_ID[m - 1]} ${y}`;
}

function showToast(msg) {
  toastEl.textContent = msg;
  toastEl.classList.remove('hidden');
  clearTimeout(showToast._t);
  showToast._t = setTimeout(() => toastEl.classList.add('hidden'), 2600);
}

async function fetchSummary() {
  try {
    const res = await fetch('/api/summary');
    if (!res.ok) throw new Error('Gagal memuat data');
    const data = await res.json();
    localStorage.setItem('bloomcycle_cache', JSON.stringify(data));
    applySummary(data);
  } catch (err) {
    const cached = localStorage.getItem('bloomcycle_cache');
    if (cached) {
      applySummary(JSON.parse(cached));
      showToast('Mode offline: menampilkan data terakhir');
    } else {
      renderAll();
    }
  }
}

function applySummary(data) {
  state.logsMap = new Map();
  (data.logs || []).forEach((l) => state.logsMap.set(l.log_date, l));
  state.cycles = data.cycles || [];
  state.prediction = data.prediction || state.prediction;
  state.settings = data.settings || state.settings;
  renderAll();
}

function renderAll() {
  renderHeaderAndStatus();
  renderCalendar();
  renderHistory();
  renderSettingsForm();
}

function renderHeaderAndStatus() {
  const name = state.settings.display_name || 'Sayang';
  greetingText.textContent = `Hai, ${name}`;
  todayLabel.textContent = formatReadableDate(todayStr);

  const pred = state.prediction;
  avgCycleVal.textContent = `${pred.average_cycle_length} hari`;
  avgPeriodVal.textContent = `${pred.average_period_days} hari`;

  const todayLog = state.logsMap.get(todayStr);
  quickLogBtn.textContent = todayLog ? 'Edit Hari Ini' : '+ Catat Hari Ini';

  if (pred.current_period_day != null) {
    statusBadge.textContent = 'Sedang Haid';
    statusHeadline.textContent = `Hari ke-${pred.current_period_day} Haid`;
    statusSub.textContent = 'Jangan lupa minum air hangat dan istirahat yang cukup ya.';
  } else if (pred.days_until_next_period != null) {
    const days = pred.days_until_next_period;
    if (days === 0) {
      statusBadge.textContent = 'Prediksi Hari Ini';
      statusHeadline.textContent = 'Perkiraan haid mulai hari ini';
    } else if (days > 0) {
      statusBadge.textContent = 'Menuju Haid';
      statusHeadline.textContent = `${days} hari lagi haid berikutnya`;
    } else {
      statusBadge.textContent = 'Pengingat';
      statusHeadline.textContent = `Telat ${Math.abs(days)} hari dari prediksi`;
    }
    statusSub.textContent = pred.next_period_start
      ? `Perkiraan mulai ${formatReadableDate(pred.next_period_start)}.`
      : 'Terus catat agar prediksi makin akurat.';
  } else {
    statusBadge.textContent = 'Siklus Kamu';
    statusHeadline.textContent = 'Belum ada catatan haid';
    statusSub.textContent = 'Tap tanggal di kalender atau tombol di bawah untuk mulai mencatat.';
  }

  renderPhaseCard(pred.current_phase);
}

function renderPhaseCard(phase) {
  const card = document.getElementById('phaseCard');
  if (!phase) {
    card.classList.add('hidden');
    return;
  }

  card.classList.remove('hidden');
  document.getElementById('phaseDayLabel').textContent = `Hari ke-${phase.cycle_day} Siklus`;
  document.getElementById('phaseTitle').textContent = phase.phase_name;
  document.getElementById('phaseSummary').textContent = phase.summary;
  document.getElementById('phaseTip').textContent = `Tips: ${phase.self_care_tip}`;

  const badge = document.getElementById('chanceBadge');
  badge.textContent = `Peluang Hamil: ${phase.pregnancy_chance}`;
  badge.className = 'chance-badge';
  const c = (phase.pregnancy_chance || '').toLowerCase();
  if (c.includes('tinggi')) {
    badge.classList.add('high');
  } else if (c.includes('sedang')) {
    badge.classList.add('med');
  } else {
    badge.classList.add('low');
  }
}

function renderCalendar() {
  const year = state.viewDate.getFullYear();
  const month = state.viewDate.getMonth();
  calendarMonthLabel.textContent = `${MONTHS_ID[month]} ${year}`;

  const firstDay = new Date(year, month, 1).getDay();
  const daysInMonth = new Date(year, month + 1, 0).getDate();

  const predictedSet = new Set(state.prediction.predicted_period_days || []);
  const fertileSet = new Set(state.prediction.fertile_window_days || []);
  const ovulationDay = state.prediction.ovulation_day || '';

  calendarGrid.innerHTML = '';

  for (let i = 0; i < firstDay; i++) {
    const empty = document.createElement('div');
    empty.className = 'day-cell empty';
    calendarGrid.appendChild(empty);
  }

  for (let d = 1; d <= daysInMonth; d++) {
    const dateStr = `${year}-${String(month + 1).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'day-cell';
    btn.textContent = d;

    const log = state.logsMap.get(dateStr);
    if (dateStr === todayStr) btn.classList.add('today');

    if (log && log.is_period) {
      btn.classList.add('is-period');
    } else if (predictedSet.has(dateStr)) {
      btn.classList.add('is-predicted');
    } else if (fertileSet.has(dateStr)) {
      btn.classList.add('is-fertile');
    }

    if (dateStr === ovulationDay && !(log && log.is_period)) {
      btn.classList.add('is-ovulation');
    }

    if (log && ((log.symptoms && log.symptoms.length > 0) || log.note)) {
      btn.classList.add('has-note');
    }

    btn.addEventListener('click', () => openLogModal(dateStr));
    calendarGrid.appendChild(btn);
  }
}

function renderHistory() {
  if (!state.cycles.length) {
    historyList.innerHTML = `<div class="empty-state">Belum ada riwayat siklus. Mulai catat hari haid pertamamu di tab Kalender.</div>`;
    return;
  }

  historyList.innerHTML = state.cycles.map((c) => {
    const cycleInfo = c.cycle_length ? ` • Siklus ${c.cycle_length} hari` : '';
    return `
      <div class="history-item">
        <div>
          <div class="history-dates">${formatReadableDate(c.start_date)} – ${formatReadableDate(c.end_date)}</div>
          <div class="history-meta">Durasi ${c.duration} hari${cycleInfo}</div>
        </div>
        <span class="history-badge">${c.duration} hr</span>
      </div>
    `;
  }).join('');
}

function renderSettingsForm() {
  document.getElementById('settingName').value = state.settings.display_name || 'Sayang';
  document.getElementById('settingCycleLen').value = state.settings.default_cycle_length || 28;
  document.getElementById('settingPeriodDays').value = state.settings.default_period_days || 5;
}

function openLogModal(dateStr) {
  const existing = state.logsMap.get(dateStr);
  logDateInput.value = dateStr;
  modalDateTitle.textContent = formatReadableDate(dateStr);

  const isPeriod = existing ? existing.is_period : true;
  isPeriodInput.checked = isPeriod;
  flowSection.classList.toggle('hidden', !isPeriod);

  state.selectedFlow = (existing && existing.flow) ? existing.flow : 'sedang';
  document.querySelectorAll('#flowChips .chip').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.flow === state.selectedFlow);
  });

  state.selectedSymptoms = new Set(existing?.symptoms || []);
  document.querySelectorAll('#symptomChips .chip').forEach((btn) => {
    btn.classList.toggle('active', state.selectedSymptoms.has(btn.dataset.symptom));
  });

  noteInput.value = existing?.note || '';
  deleteLogBtn.classList.toggle('hidden', !existing);
  logModal.classList.remove('hidden');
}

function closeLogModal() {
  logModal.classList.add('hidden');
}

// Event Listeners
document.getElementById('prevMonthBtn').addEventListener('click', () => {
  state.viewDate = new Date(state.viewDate.getFullYear(), state.viewDate.getMonth() - 1, 1);
  renderCalendar();
});

document.getElementById('nextMonthBtn').addEventListener('click', () => {
  state.viewDate = new Date(state.viewDate.getFullYear(), state.viewDate.getMonth() + 1, 1);
  renderCalendar();
});

document.getElementById('goTodayBtn').addEventListener('click', () => {
  state.viewDate = new Date();
  renderCalendar();
});

quickLogBtn.addEventListener('click', () => openLogModal(todayStr));
document.getElementById('closeModalBtn').addEventListener('click', closeLogModal);
logModal.addEventListener('click', (e) => {
  if (e.target === logModal) closeLogModal();
});

isPeriodInput.addEventListener('change', () => {
  flowSection.classList.toggle('hidden', !isPeriodInput.checked);
});

document.querySelectorAll('#flowChips .chip').forEach((btn) => {
  btn.addEventListener('click', () => {
    state.selectedFlow = btn.dataset.flow;
    document.querySelectorAll('#flowChips .chip').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
  });
});

document.querySelectorAll('#symptomChips .chip').forEach((btn) => {
  btn.addEventListener('click', () => {
    const s = btn.dataset.symptom;
    if (state.selectedSymptoms.has(s)) {
      state.selectedSymptoms.delete(s);
      btn.classList.remove('active');
    } else {
      state.selectedSymptoms.add(s);
      btn.classList.add('active');
    }
  });
});

document.getElementById('logForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const payload = {
    log_date: logDateInput.value,
    is_period: isPeriodInput.checked,
    flow: isPeriodInput.checked ? state.selectedFlow : '',
    symptoms: Array.from(state.selectedSymptoms),
    note: noteInput.value.trim()
  };

  try {
    const res = await fetch('/api/logs', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (!res.ok) throw new Error();
    closeLogModal();
    showToast('Catatan tersimpan');
    await fetchSummary();
  } catch {
    showToast('Gagal menyimpan, cek koneksi server');
  }
});

deleteLogBtn.addEventListener('click', async () => {
  const dateStr = logDateInput.value;
  try {
    const res = await fetch(`/api/logs/${dateStr}`, { method: 'DELETE' });
    if (!res.ok) throw new Error();
    closeLogModal();
    showToast('Catatan dihapus');
    await fetchSummary();
  } catch {
    showToast('Gagal menghapus catatan');
  }
});

// Range Modal Logic
const rangeModal = document.getElementById('rangeModal');
const rangeStartInput = document.getElementById('rangeStartInput');
const rangeEndInput = document.getElementById('rangeEndInput');
let selectedRangeFlow = 'sedang';

function getPeriodDurationDays() {
  return state.prediction.average_period_days || state.settings.default_period_days || 5;
}

document.getElementById('openRangeBtn').addEventListener('click', () => {
  const end = new Date();
  const start = new Date();
  start.setDate(end.getDate() - (getPeriodDurationDays() - 1));
  rangeStartInput.value = formatDate(start);
  rangeEndInput.value = formatDate(end);
  rangeModal.classList.remove('hidden');
});

document.getElementById('closeRangeModalBtn').addEventListener('click', () => {
  rangeModal.classList.add('hidden');
});

rangeModal.addEventListener('click', (e) => {
  if (e.target === rangeModal) rangeModal.classList.add('hidden');
});

rangeStartInput.addEventListener('change', () => {
  if (!rangeStartInput.value) return;
  const [y, m, d] = rangeStartInput.value.split('-').map(Number);
  const end = new Date(y, m - 1, d);
  end.setDate(end.getDate() + (getPeriodDurationDays() - 1));
  rangeEndInput.value = formatDate(end);
});

document.querySelectorAll('#rangeFlowChips .chip').forEach((btn) => {
  btn.addEventListener('click', () => {
    selectedRangeFlow = btn.dataset.flow;
    document.querySelectorAll('#rangeFlowChips .chip').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
  });
});

document.getElementById('rangeForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const startDate = rangeStartInput.value;
  const endDate = rangeEndInput.value;

  if (!startDate || !endDate || endDate < startDate) {
    showToast('Tanggal selesai harus setelah tanggal mulai');
    return;
  }

  try {
    const res = await fetch('/api/logs/range', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        start_date: startDate,
        end_date: endDate,
        flow: selectedRangeFlow
      })
    });
    const data = await res.json();
    if (!res.ok) {
      showToast(data.error || 'Gagal menyimpan rentang haid');
      return;
    }
    rangeModal.classList.add('hidden');
    showToast('Rentang haid tersimpan');
    await fetchSummary();
  } catch {
    showToast('Gagal menyimpan, cek koneksi server');
  }
});

document.getElementById('settingsForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const payload = {
    display_name: document.getElementById('settingName').value.trim() || 'Sayang',
    default_cycle_length: Number(document.getElementById('settingCycleLen').value),
    default_period_days: Number(document.getElementById('settingPeriodDays').value)
  };

  try {
    const res = await fetch('/api/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (!res.ok) throw new Error();
    showToast('Pengaturan disimpan');
    await fetchSummary();
  } catch {
    showToast('Gagal menyimpan pengaturan');
  }
});

// Bottom tabs
document.querySelectorAll('.nav-item').forEach((btn) => {
  btn.addEventListener('click', () => {
    const target = btn.dataset.tab;
    document.querySelectorAll('.nav-item').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
    document.querySelectorAll('.tab-view').forEach((v) => v.classList.remove('active'));
    document.getElementById(`tab-${target}`).classList.add('active');
  });
});

// PWA Install prompt & Service Worker
window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault();
  state.deferredInstallPrompt = e;
  installBtn.classList.remove('hidden');
});

installBtn.addEventListener('click', async () => {
  if (!state.deferredInstallPrompt) return;
  state.deferredInstallPrompt.prompt();
  await state.deferredInstallPrompt.userChoice;
  state.deferredInstallPrompt = null;
  installBtn.classList.add('hidden');
});

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js')
      .then(() => refreshPushUI())
      .catch(() => {});
  });
}

// Web Push Notification Controls
const togglePushBtn = document.getElementById('togglePushBtn');
const testPushBtn = document.getElementById('testPushBtn');
const pushStatusText = document.getElementById('pushStatusText');

function urlBase64ToUint8Array(base64String) {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const rawData = atob(base64);
  const outputArray = new Uint8Array(rawData.length);
  for (let i = 0; i < rawData.length; ++i) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}

async function refreshPushUI() {
  if (!('serviceWorker' in navigator) || !('PushManager' in window)) {
    togglePushBtn.disabled = true;
    togglePushBtn.textContent = 'Browser Tidak Mendukung';
    return;
  }

  const reg = await navigator.serviceWorker.ready;
  const sub = await reg.pushManager.getSubscription();
  if (sub) {
    togglePushBtn.textContent = 'Nonaktifkan Notif';
    togglePushBtn.className = 'secondary-btn';
    testPushBtn.classList.remove('hidden');
    pushStatusText.textContent = 'Notifikasi aktif! Pengingat akan dikirim ke perangkat ini.';
  } else {
    togglePushBtn.textContent = 'Aktifkan Notifikasi';
    togglePushBtn.className = 'primary-btn';
    testPushBtn.classList.add('hidden');
    pushStatusText.textContent = 'Terima pengingat H-2 haid, hari mulai haid, dan masa subur walaupun web sedang ditutup.';
  }
}

togglePushBtn.addEventListener('click', async () => {
  if (!('serviceWorker' in navigator) || !('PushManager' in window)) return;

  try {
    const reg = await navigator.serviceWorker.ready;
    const existing = await reg.pushManager.getSubscription();

    if (existing) {
      await fetch('/api/push/unsubscribe', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ endpoint: existing.endpoint })
      });
      await existing.unsubscribe();
      showToast('Notifikasi dinonaktifkan');
      await refreshPushUI();
      return;
    }

    const perm = await Notification.requestPermission();
    if (perm !== 'granted') {
      showToast('Izin notifikasi ditolak browser');
      return;
    }

    const keyRes = await fetch('/api/push/vapid-public-key');
    if (!keyRes.ok) throw new Error();
    const { public_key: publicKey } = await keyRes.json();

    const sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(publicKey)
    });

    const saveRes = await fetch('/api/push/subscribe', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(sub.toJSON())
    });
    if (!saveRes.ok) throw new Error();

    showToast('Notifikasi berhasil diaktifkan!');
    await refreshPushUI();
  } catch {
    showToast('Gagal mengaktifkan notifikasi');
  }
});

testPushBtn.addEventListener('click', async () => {
  try {
    const res = await fetch('/api/push/test', { method: 'POST' });
    const data = await res.json();
    if (!res.ok) {
      showToast(data.error || 'Gagal mengirim tes notifikasi');
      return;
    }
    showToast('Tes notifikasi terkirim!');
  } catch {
    showToast('Gagal mengirim tes notifikasi');
  }
});

// Pull-to-Refresh
const ptrIndicator = document.getElementById('ptrIndicator');
const ptrText = document.getElementById('ptrText');
let ptrStartY = null;
let ptrPullDistance = 0;
let ptrRefreshing = false;
const PTR_THRESHOLD = 56;

document.addEventListener('touchstart', (e) => {
  if (ptrRefreshing || window.scrollY > 0) return;
  if (!logModal.classList.contains('hidden') || !rangeModal.classList.contains('hidden')) return;
  ptrStartY = e.touches[0].clientY;
  ptrPullDistance = 0;
  ptrIndicator.style.transition = 'none';
}, { passive: true });

document.addEventListener('touchmove', (e) => {
  if (ptrStartY === null || ptrRefreshing) return;
  const deltaY = e.touches[0].clientY - ptrStartY;
  if (deltaY <= 0) {
    ptrPullDistance = 0;
    ptrIndicator.style.height = '0px';
    ptrIndicator.classList.remove('visible');
    return;
  }

  ptrPullDistance = Math.min(deltaY * 0.45, 76);
  ptrIndicator.style.height = `${ptrPullDistance}px`;
  ptrIndicator.classList.add('visible');
  ptrText.textContent = ptrPullDistance >= PTR_THRESHOLD ? 'Lepas untuk refresh' : 'Tarik untuk refresh';
}, { passive: true });

document.addEventListener('touchend', async () => {
  if (ptrStartY === null || ptrRefreshing) return;
  ptrStartY = null;
  ptrIndicator.style.transition = 'height 0.2s ease, opacity 0.2s ease';

  if (ptrPullDistance >= PTR_THRESHOLD) {
    ptrRefreshing = true;
    ptrIndicator.style.height = '48px';
    ptrIndicator.classList.add('refreshing');
    ptrText.textContent = 'Memperbarui...';
    await fetchSummary();
    showToast('Data diperbarui');
    ptrRefreshing = false;
  }

  ptrPullDistance = 0;
  ptrIndicator.classList.remove('visible', 'refreshing');
  ptrIndicator.style.height = '0px';
});

fetchSummary();
