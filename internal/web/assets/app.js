'use strict';

/* ------------------------------------------------------------------ helpers */
const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
const fmt = (n) => new Intl.NumberFormat('ru-RU').format(Number(n) || 0);
const rub = (n) => fmt(n) + ' ₽';
const esc = (s) =>
  String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

const OP_LABELS = {
  supply: 'Поставка',
  sale: 'Продажа',
  expense: 'Расход',
  withdrawal: 'Забрано себе',
  auto_order: 'Автозаказ',
};

async function api(method, path, body) {
  const opts = { method, headers: { 'Content-Type': 'application/json' } };
  if (body !== undefined) opts.body = JSON.stringify(body);
  const res = await fetch(path, opts);
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const err = new Error((data && data.message) || `Ошибка ${res.status}`);
    err.code = data && data.error;
    err.details = data && data.details;
    throw err;
  }
  return data;
}

function toast(message, kind = 'info') {
  const el = $('#toast');
  el.textContent = message;
  el.className = `toast ${kind}`;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add('hidden'), 4500);
}

// withBusy disables a button while its async action runs.
async function withBusy(btn, fn) {
  if (btn) {
    btn.disabled = true;
    btn.dataset.label = btn.textContent;
    btn.textContent = '…';
  }
  try {
    return await fn();
  } finally {
    if (btn) {
      btn.disabled = false;
      if (btn.dataset.label) {
        btn.textContent = btn.dataset.label;
        delete btn.dataset.label;
      }
    }
  }
}

const state = {
  tab: 'dashboard',
  game: null,
  shops: [],
  products: [],
  shopId: null,
  stageLabel: '',
  upgrade: null,
  ops: { page: 1, limit: 20, type: '', q: '', product: '' },
  lastEvents: [],
  adaptationProduct: null,
};

function currentShop() {
  return state.shops.find((s) => s.id === state.shopId) || state.shops[0];
}

/* --------------------------------------------------------------- bootstrap */
document.addEventListener('DOMContentLoaded', init);

async function init() {
  $$('#nav button').forEach((btn) => {
    btn.addEventListener('click', () => switchTab(btn.dataset.tab));
  });
  const helpBtn = $('#helpBtn');
  if (helpBtn) helpBtn.addEventListener('click', () => startTour());
  try {
    await loadState();
  } catch (err) {
    toast(err.message, 'error');
  }
  await render();
  if (!tourSeen()) {
    await startTour();
  }
}

async function loadState() {
  const data = await api('GET', '/api/state');
  state.game = data.game;
  state.shops = data.shops || [];
  state.products = data.products || [];
  state.stageLabel = data.stage_label;
  state.upgrade = data.upgrade || null;
  if (!state.shopId && state.shops.length) state.shopId = state.shops[0].id;
  if (!state.shops.some((s) => s.id === state.shopId) && state.shops.length) {
    state.shopId = state.shops[0].id;
  }
}

function renderBadges() {
  if (state.game) {
    $('#stageBadge').textContent = state.stageLabel || state.game.stage;
    $('#dayBadge').textContent = 'День ' + state.game.day;
  }
}

async function switchTab(tab) {
  state.tab = tab;
  $$('#nav button').forEach((b) => b.classList.toggle('active', b.dataset.tab === tab));
  $$('.tab').forEach((s) => s.classList.toggle('active', s.id === 'tab-' + tab));
  await render();
}

async function render() {
  renderBadges();
  const tab = state.tab;
  const section = $('#tab-' + tab);
  if (section) section.innerHTML = '<div class="loading">Загрузка…</div>';
  try {
    if (tab === 'dashboard') await renderDashboard();
    else if (tab === 'shop') await renderShop();
    else if (tab === 'operations') await renderOperations();
    else if (tab === 'report') await renderReport();
    else if (tab === 'automation') await renderAutomation();
    else if (tab === 'adaptation') await renderAdaptation();
  } catch (err) {
    toast(err.message, 'error');
    const sec = $('#tab-' + tab);
    if (sec) sec.innerHTML = `<div class="empty">Не удалось загрузить: ${esc(err.message)}</div>`;
  }
}

/* --------------------------------------------------------------- dashboard */
async function renderDashboard() {
  await loadState();
  const sec = $('#tab-dashboard');
  const shop = currentShop();
  const shopTotal = state.shops.reduce((acc, s) => acc + s.money, 0);
  const up = state.upgrade;

  let upgradeHtml = '<div class="card"><h3>Развитие</h3><div class="hint">Максимальный этап достигнут.</div></div>';
  if (up) {
    upgradeHtml = `
      <div class="card accent">
        <h3>Следующий этап: ${esc(up.next_label)}</h3>
        <div class="value small">${rub(up.have_money)} / ${rub(up.need_money)}</div>
        <div class="hint">День ${up.day} (нужно ≥ ${up.need_day}).</div>
        <div style="margin-top:12px">
          <button class="btn" id="upgradeBtn" ${up.can ? '' : 'disabled'}>Перейти на «${esc(up.next_label)}»</button>
        </div>
      </div>`;
  }

  const shopsHtml = state.shops
    .map(
      (s) => `<tr>
        <td>${esc(s.name)}</td>
        <td>${esc(s.kind === 'store' ? 'магазин' : 'ларёк')}</td>
        <td class="num">${rub(s.money)}</td>
        <td class="num">${fmt(s.initial_money)} ₽</td>
      </tr>`,
    )
    .join('');

  const eventsHtml = state.lastEvents.length
    ? `<div class="card"><h3>События последней симуляции</h3><ul class="hint">${state.lastEvents
        .map((e) => `<li>${esc(e)}</li>`)
        .join('')}</ul></div>`
    : '';

  const networkHtml =
    state.game && state.game.stage === 'network'
      ? `<div class="card">
          <h3>Открыть новый магазин</h3>
          <div class="hint">Стоимость: 5000 ₽ из личных денег игрока.</div>
          <div class="form-row" style="margin-top:10px">
            <input id="newShopName" placeholder="Название магазина">
            <button class="btn" id="openShopBtn">Открыть</button>
          </div>
        </div>`
      : '';

  sec.innerHTML = `
    <h1>Дашборд</h1>
    <p class="subtitle">${esc(state.stageLabel)} · день ${state.game.day} · ${esc(shop ? shop.name : '')}</p>
    <div class="grid">
      <div class="card"><h3>Этап</h3><div class="value">${esc(state.stageLabel)}</div></div>
      <div class="card"><h3>Игровой день</h3><div class="value">${state.game.day}</div></div>
      <div class="card"><h3>Деньги магазинов</h3><div class="value">${rub(shopTotal)}</div></div>
      <div class="card"><h3>Личные деньги</h3><div class="value">${rub(state.game.player_money)}</div></div>
    </div>
    <div class="section grid">
      ${upgradeHtml}
      <div class="card">
        <h3>Симуляция дней</h3>
        <div class="hint">Покупатели приходят, срабатывают автозаказы и списывается аренда.</div>
        <div class="form-row" style="margin-top:10px">
          <input id="daysInput" type="number" min="1" max="365" value="5" style="width:90px">
          <button class="btn" id="advanceBtn">Симулировать</button>
        </div>
      </div>
      ${networkHtml}
    </div>
    ${eventsHtml}
    <div class="section">
      <h2>Магазины</h2>
      <div class="table-wrap">
        <table>
          <thead><tr><th>Название</th><th>Тип</th><th class="num">Деньги</th><th class="num">Стартовые</th></tr></thead>
          <tbody>${shopsHtml}</tbody>
        </table>
      </div>
    </div>`;

  const upgradeBtn = $('#upgradeBtn');
  if (upgradeBtn) upgradeBtn.addEventListener('click', doUpgrade);
  const advanceBtn = $('#advanceBtn');
  if (advanceBtn) advanceBtn.addEventListener('click', doAdvance);
  const openShopBtn = $('#openShopBtn');
  if (openShopBtn) openShopBtn.addEventListener('click', doOpenShop);
}

async function doUpgrade() {
  await withBusy($('#upgradeBtn'), async () => {
    try {
      const res = await api('POST', '/api/game/upgrade');
      toast('Новый этап: ' + res.stage_label, 'success');
      await loadState();
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

async function doAdvance() {
  const days = Number($('#daysInput').value || 1);
  await withBusy($('#advanceBtn'), async () => {
    try {
      const res = await api('POST', '/api/game/advance-day', { days });
      state.lastEvents = res.events || [];
      toast(`Прошло дней: ${res.days}, операций: ${res.operations}`, 'success');
      await loadState();
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

async function doOpenShop() {
  const name = $('#newShopName').value.trim();
  await withBusy($('#openShopBtn'), async () => {
    try {
      await api('POST', '/api/shops', { name });
      toast('Магазин открыт', 'success');
      await loadState();
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

/* -------------------------------------------------------------------- shop */
async function renderShop() {
  await loadState();
  const sec = $('#tab-shop');
  const shop = currentShop();
  if (!shop) {
    sec.innerHTML = '<div class="empty">Магазина пока нет</div>';
    return;
  }
  const inventory = await api('GET', `/api/shops/${shop.id}/inventory`);

  const shopSelect =
    state.shops.length > 1
      ? `<select id="shopSelect">${state.shops
          .map(
            (s) => `<option value="${s.id}" ${s.id === shop.id ? 'selected' : ''}>${esc(s.name)}</option>`,
          )
          .join('')}</select>`
      : '';

  const rows = inventory
    .map(
      (item) => `<tr>
        <td>${esc(item.name)}</td>
        <td>${esc(item.unit)}</td>
        <td class="num">${fmt(item.qty)}</td>
        <td class="num">${rub(item.buy_price)}</td>
        <td class="num">${rub(item.sell_price)}</td>
        <td>
          <input id="sup-${item.product_id}" type="number" min="1" value="5" style="width:70px">
          <button class="btn tiny secondary" data-action="supply" data-pid="${item.product_id}">Поставка</button>
        </td>
        <td>
          <input id="sale-${item.product_id}" type="number" min="1" value="1" style="width:70px">
          <button class="btn tiny" data-action="sale" data-pid="${item.product_id}">Продать</button>
        </td>
      </tr>`,
    )
    .join('');

  sec.innerHTML = `
    <h1>Магазин</h1>
    <p class="subtitle">${esc(shop.name)} · деньги: ${rub(shop.money)} ${shopSelect}</p>
    <div class="table-wrap">
      <table>
        <thead>
          <tr><th>Товар</th><th>Ед.</th><th class="num">Остаток</th><th class="num">Закупка</th><th class="num">Цена</th><th>Поставка</th><th>Продажа</th></tr>
        </thead>
        <tbody>${rows || '<tr><td colspan="7"><div class="empty">Остатков пока нет — примите поставку</div></td></tr>'}</tbody>
      </table>
    </div>
    <div class="section card">
      <h3>Забрать деньги себе</h3>
      <div class="form-row">
        <input id="withdrawAmount" type="number" min="1" value="100" style="width:120px">
        <button class="btn" id="withdrawBtn">Забрать</button>
      </div>
    </div>`;

  const shopSelectEl = $('#shopSelect');
  if (shopSelectEl) shopSelectEl.addEventListener('change', (e) => {
    state.shopId = Number(e.target.value);
    render();
  });
  $$('[data-action]').forEach((btn) => {
    btn.addEventListener('click', () => doStockAction(btn.dataset.action, Number(btn.dataset.pid), btn));
  });
  const withdrawBtn = $('#withdrawBtn');
  if (withdrawBtn) withdrawBtn.addEventListener('click', () => doWithdraw(withdrawBtn));
}

async function doStockAction(kind, productId, btn) {
  const shop = currentShop();
  const inputId = (kind === 'supply' ? 'sup-' : 'sale-') + productId;
  const qty = Number($('#' + inputId).value || 0);
  await withBusy(btn, async () => {
    try {
      await api('POST', `/api/shops/${shop.id}/${kind}`, { product_id: productId, qty });
      toast(kind === 'supply' ? 'Поставка оформлена' : 'Продажа оформлена', 'success');
      await loadState();
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

async function doWithdraw(btn) {
  const shop = currentShop();
  const amount = Number($('#withdrawAmount').value || 0);
  await withBusy(btn, async () => {
    try {
      await api('POST', `/api/shops/${shop.id}/withdraw`, { amount });
      toast('Деньги забраны', 'success');
      await loadState();
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

/* -------------------------------------------------------------- operations */
async function renderOperations() {
  await loadState();
  const sec = $('#tab-operations');
  const shop = currentShop();
  if (!shop) {
    sec.innerHTML = '<div class="empty">Нет магазина</div>';
    return;
  }
  const f = state.ops;
  const params = new URLSearchParams();
  params.set('page', f.page);
  params.set('limit', f.limit);
  if (f.type) params.set('type', f.type);
  if (f.q) params.set('q', f.q);
  if (f.product) params.set('product', f.product);

  const data = await api('GET', `/api/shops/${shop.id}/operations?${params.toString()}`);
  const items = data.items || [];
  const totalPages = Math.max(1, Math.ceil(data.total / data.limit));

  const typeOptions = ['', ...Object.keys(OP_LABELS)]
    .map((t) => `<option value="${t}" ${f.type === t ? 'selected' : ''}>${t ? OP_LABELS[t] : 'Все типы'}</option>`)
    .join('');
  const productOptions = `<option value="">Все товары</option>` +
    state.products
      .map((p) => `<option value="${p.id}" ${String(f.product) === String(p.id) ? 'selected' : ''}>${esc(p.name)}</option>`)
      .join('');

  const rows = items
    .map(
      (op) => `<tr>
        <td>${op.id}</td>
        <td>${op.day}</td>
        <td>${esc(OP_LABELS[op.type] || op.type)}</td>
        <td>${esc(productName(op.product_id))}</td>
        <td class="num">${op.qty}</td>
        <td class="num">${rub(op.unit_price)}</td>
        <td class="num ${op.amount >= 0 ? 'pos' : 'neg'}">${rub(op.amount)}</td>
        <td>${esc(op.counterparty || op.note)}</td>
      </tr>`,
    )
    .join('');

  sec.innerHTML = `
    <h1>Журнал операций</h1>
    <p class="subtitle">Всего записей: ${data.total}</p>
    <div class="form-row" style="margin-bottom:14px">
      <select id="opType">${typeOptions}</select>
      <select id="opProduct">${productOptions}</select>
      <input id="opQuery" placeholder="Поиск по контрагенту/заметке" value="${esc(f.q)}">
      <button class="btn" id="opApply">Применить</button>
    </div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>#</th><th>День</th><th>Тип</th><th>Товар</th><th class="num">Кол-во</th><th class="num">Цена</th><th class="num">Сумма</th><th>Контрагент</th></tr></thead>
        <tbody>${rows || '<tr><td colspan="8"><div class="empty">Операций пока нет</div></td></tr>'}</tbody>
      </table>
    </div>
    <div class="pager">
      <button class="btn tiny secondary" id="opPrev" ${f.page <= 1 ? 'disabled' : ''}>← Назад</button>
      <span>Страница ${f.page} из ${totalPages}</span>
      <button class="btn tiny secondary" id="opNext" ${f.page >= totalPages ? 'disabled' : ''}>Вперёд →</button>
    </div>`;

  $('#opApply').addEventListener('click', () => {
    state.ops.type = $('#opType').value;
    state.ops.product = $('#opProduct').value;
    state.ops.q = $('#opQuery').value.trim();
    state.ops.page = 1;
    render();
  });
  $('#opPrev').addEventListener('click', () => {
    state.ops.page = Math.max(1, f.page - 1);
    render();
  });
  $('#opNext').addEventListener('click', () => {
    state.ops.page = f.page + 1;
    render();
  });
}

function productName(id) {
  const p = state.products.find((x) => x.id === id);
  return p ? p.name : id == null ? '—' : '#' + id;
}

/* ------------------------------------------------------------------ report */
async function renderReport() {
  await loadState();
  const sec = $('#tab-report');
  const shop = currentShop();
  if (!shop) {
    sec.innerHTML = '<div class="empty">Нет магазина</div>';
    return;
  }
  const params = new URLSearchParams();
  params.set('shop_id', shop.id);
  const fromEl = $('#reportFrom');
  const toEl = $('#reportTo');
  const from = fromEl ? Number(fromEl.value) : 1;
  const to = toEl ? Number(toEl.value) : state.game.day;
  params.set('from', from);
  params.set('to', to);

  const rep = await api('GET', '/api/reports/period?' + params.toString());
  const reconClass = rep.reconciled ? 'good' : 'bad';
  const reconText = rep.reconciled
    ? `Сходится: ${rub(rep.computed_money)} = ${rub(rep.current_money)}`
    : `Расхождение: расчёт ${rub(rep.computed_money)}, факт ${rub(rep.current_money)}`;

  sec.innerHTML = `
    <h1>Отчёт за период</h1>
    <div class="form-row" style="margin-bottom:16px">
      <label>С дня <input id="reportFrom" type="number" min="1" value="${from}" style="width:80px"></label>
      <label>По день <input id="reportTo" type="number" min="1" value="${to}" style="width:80px"></label>
      <button class="btn" id="reportApply">Показать</button>
    </div>
    <div class="grid">
      <div class="card good"><h3>Продажи</h3><div class="value">${rub(rep.sales)}</div></div>
      <div class="card"><h3>Поставки</h3><div class="value">${rub(rep.supplies)}</div></div>
      <div class="card"><h3>Автозаказы</h3><div class="value">${rub(rep.auto_orders)}</div></div>
      <div class="card"><h3>Расходы</h3><div class="value">${rub(rep.expenses)}</div></div>
      <div class="card"><h3>Забрано себе</h3><div class="value">${rub(rep.withdrawals)}</div></div>
      <div class="card"><h3>Итог периода</h3><div class="value ${rep.net >= 0 ? 'pos' : 'neg'}">${rub(rep.net)}</div></div>
    </div>
    <div class="section card ${reconClass}">
      <h3>Сверка с журналом</h3>
      <div class="value small">${reconText}</div>
      <div class="hint">Стартовые деньги: ${rub(rep.starting_money)} · текущие: ${rub(rep.current_money)}</div>
    </div>`;

  $('#reportApply').addEventListener('click', renderReport);
}

/* -------------------------------------------------------------- automation */
async function renderAutomation() {
  await loadState();
  const sec = $('#tab-automation');
  const shop = currentShop();
  if (!shop) {
    sec.innerHTML = '<div class="empty">Нет магазина</div>';
    return;
  }
  const rules = await api('GET', `/api/automation-rules?shop_id=${shop.id}`);

  const rows = rules
    .map(
      (r) => `<tr>
        <td>${r.id}</td>
        <td>${esc(productName(r.product_id))}</td>
        <td class="num">${r.min_stock}</td>
        <td class="num">${r.order_qty}</td>
        <td>${r.enabled ? '<span class="pos">вкл</span>' : '<span class="neg">выкл</span>'}</td>
        <td>${r.last_triggered_day == null ? '—' : 'день ' + r.last_triggered_day}</td>
        <td>
          <button class="btn tiny secondary" data-toggle="${r.id}">${r.enabled ? 'Выключить' : 'Включить'}</button>
          <button class="btn tiny danger" data-del="${r.id}">Удалить</button>
        </td>
      </tr>`,
    )
    .join('');

  const productOptions = state.products
    .map((p) => `<option value="${p.id}">${esc(p.name)}</option>`)
    .join('');

  sec.innerHTML = `
    <h1>Автоматизация</h1>
    <p class="subtitle">Правило заказывает товар, когда остаток опускается ниже порога.</p>
    <div class="table-wrap">
      <table>
        <thead><tr><th>#</th><th>Товар</th><th class="num">Порог</th><th class="num">Заказ</th><th>Статус</th><th>Срабатывало</th><th></th></tr></thead>
        <tbody>${rows || '<tr><td colspan="7"><div class="empty">Правил пока нет</div></td></tr>'}</tbody>
      </table>
    </div>
    <div class="section card">
      <h3>Новое правило</h3>
      <div class="form-row">
        <select id="ruleProduct">${productOptions}</select>
        <label>Порог <input id="ruleMin" type="number" min="0" value="5" style="width:80px"></label>
        <label>Заказ <input id="ruleQty" type="number" min="1" value="10" style="width:80px"></label>
        <label><input id="ruleEnabled" type="checkbox" checked> включено</label>
        <button class="btn" id="ruleCreate">Добавить</button>
      </div>
    </div>`;

  $$('[data-toggle]').forEach((btn) => {
    btn.addEventListener('click', () => toggleRule(Number(btn.dataset.toggle), rules, btn));
  });
  $$('[data-del]').forEach((btn) => {
    btn.addEventListener('click', () => deleteRule(Number(btn.dataset.del), btn));
  });
  $('#ruleCreate').addEventListener('click', () => createRule($('#ruleCreate')));
}

async function createRule(btn) {
  const shop = currentShop();
  await withBusy(btn, async () => {
    try {
      await api('POST', '/api/automation-rules', {
        shop_id: shop.id,
        product_id: Number($('#ruleProduct').value),
        min_stock: Number($('#ruleMin').value),
        order_qty: Number($('#ruleQty').value),
        enabled: $('#ruleEnabled').checked,
      });
      toast('Правило добавлено', 'success');
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

async function toggleRule(id, rules, btn) {
  const rule = rules.find((r) => r.id === id);
  if (!rule) return;
  await withBusy(btn, async () => {
    try {
      await api('PUT', '/api/automation-rules/' + id, {
        shop_id: rule.shop_id,
        product_id: rule.product_id,
        min_stock: rule.min_stock,
        order_qty: rule.order_qty,
        enabled: !rule.enabled,
      });
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

async function deleteRule(id, btn) {
  await withBusy(btn, async () => {
    try {
      await api('DELETE', '/api/automation-rules/' + id);
      toast('Правило удалено');
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

/* --------------------------------------------------------------- adaptation */
async function renderAdaptation() {
  await loadState();
  const sec = $('#tab-adaptation');
  const items = await api('GET', '/api/adaptation');

  const rows = items
    .map(
      (a) => `<tr>
        <td>${esc(a.name)}</td>
        <td class="num">${Number(a.base_demand).toFixed(1)}</td>
        <td class="num">${Number(a.weight).toFixed(2)}</td>
        <td class="num">${a.updated_day}</td>
        <td><button class="btn tiny secondary" data-hist="${a.product_id}">История</button></td>
      </tr>`,
    )
    .join('');

  let historyHtml = '';
  if (state.adaptationProduct != null) {
    const history = await api('GET', `/api/adaptation/${state.adaptationProduct}/history`);
    const hrows = history
      .map(
        (h) => `<tr>
          <td>${h.day}</td>
          <td class="num">${h.sold_qty}</td>
          <td class="num">${Number(h.weight_before).toFixed(2)}</td>
          <td class="num">${Number(h.weight_after).toFixed(2)}</td>
        </tr>`,
      )
      .join('');
    historyHtml = `
      <div class="section">
        <h2>История адаптации: ${esc(productName(state.adaptationProduct))}</h2>
        <div class="table-wrap">
          <table>
            <thead><tr><th>День</th><th class="num">Продано</th><th class="num">Вес до</th><th class="num">Вес после</th></tr></thead>
            <tbody>${hrows || '<tr><td colspan="4"><div class="empty">Пока нет данных</div></td></tr>'}</tbody>
          </table>
        </div>
      </div>`;
  }

  sec.innerHTML = `
    <h1>Адаптация спроса</h1>
    <p class="subtitle">Вес спроса меняется по факту продаж (сглаживание α = 0.3) и влияет на будущие дни, но не меняет прошлые операции.</p>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Товар</th><th class="num">Базовый спрос</th><th class="num">Вес</th><th class="num">Обновлён</th><th></th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>
    <div class="section">
      <button class="btn secondary" id="resetAdaptation">Сбросить адаптацию (веса = 1.0)</button>
    </div>
    ${historyHtml}`;

  $$('[data-hist]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.adaptationProduct = Number(btn.dataset.hist);
      render();
    });
  });
  $('#resetAdaptation').addEventListener('click', async () => {
    try {
      await api('POST', '/api/adaptation/reset');
      state.adaptationProduct = null;
      toast('Адаптация сброшена', 'success');
      await render();
    } catch (err) {
      toast(err.message, 'error');
    }
  });
}

/* -------------------------------------------------------------- onboarding */
const TOUR_KEY = 'shopgame_tutorial_v1';
const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const TOUR_STEPS = [
  {
    tab: 'dashboard',
    selector: null,
    title: 'Вы — владелец ларька 🏪',
    text: 'Цель игры — развить маленький ларёк до магазина и торговой сети. Вы закупаете товар, продаёте его покупателям, следите за остатками и деньгами. Этот короткий тур покажет основные элементы. Его можно пропустить и открыть снова кнопкой «?».',
  },
  {
    tab: 'dashboard',
    selector: '#tab-dashboard .grid',
    title: 'Ключевые показатели',
    text: 'Этап, игровой день, деньги магазина (на закупки и аренду) и личные деньги (то, что вы забрали себе). Это разные счёта — не путайте их.',
  },
  {
    tab: 'dashboard',
    selector: '#advanceBtn',
    title: 'Симуляция дней',
    text: 'Нажмите «Симулировать» — пройдут игровые дни: придут покупатели, пройдут продажи, спишется аренда и сработают правила автозаказа.',
  },
  {
    tab: 'shop',
    selector: '#tab-shop .table-wrap',
    title: 'Магазин: остатки и цены',
    text: 'Здесь видно, сколько товара лежит на полке, закупочную и продажную цену. Если товара нет — продать его нельзя.',
  },
  {
    tab: 'shop',
    selector: '#withdrawBtn',
    title: 'Поставка, продажа и вывод',
    text: '«Поставка» пополняет остаток и списывает деньги магазина. «Продать» уменьшает остаток и увеличивает деньги. «Забрать» переводит деньги магазина в личные — на них можно открыть новый магазин.',
  },
  {
    tab: 'operations',
    selector: '#tab-operations .table-wrap',
    title: 'Журнал операций',
    text: 'Каждая операция объясняет, как изменились остатки и деньги. Таблицу можно искать, фильтровать по типу и товару и листать — удобно сверять большие потоки.',
  },
  {
    tab: 'report',
    selector: '#tab-report .grid',
    title: 'Отчёт и сверка',
    text: 'Отчёт суммирует продажи, поставки, расходы, выводы и итог за период. Блок «Сверка» проверяет: стартовые деньги + все операции = текущие деньги.',
  },
  {
    tab: 'automation',
    selector: '#tab-automation .table-wrap',
    title: 'Автоматизация',
    text: 'Правило заказывает товар, когда остаток опускается ниже порога. В журнале появится операция «Автозаказ», а у правила — день срабатывания.',
  },
  {
    tab: 'adaptation',
    selector: '#tab-adaptation .table-wrap',
    title: 'Адаптация спроса',
    text: 'Система меняет вес спроса по фактическим продажам. «История» показывает «вес до/после», а кнопка сброса возвращает все веса к 1.0. Адаптация влияет только на будущие дни.',
  },
  {
    tab: 'dashboard',
    selector: '#upgradeBtn',
    title: 'Развитие: ларёк → магазин → сеть',
    text: 'Копите деньги и выполняйте условия перехода. На этапе «Сеть» можно открывать новые магазины. Цель — торговая сеть!',
  },
];

let tourState = null;

function tourSeen() {
  try {
    return localStorage.getItem(TOUR_KEY) === '1';
  } catch (err) {
    return true;
  }
}

function markTourSeen() {
  try {
    localStorage.setItem(TOUR_KEY, '1');
  } catch (err) {
    /* storage unavailable — ignore */
  }
}

async function startTour() {
  if (tourState) return;
  buildTourDom();
  tourState = { index: 0 };
  await showTourStep(0);
}

function buildTourDom() {
  const backdrop = document.createElement('div');
  backdrop.className = 'tour-backdrop';
  const card = document.createElement('div');
  card.className = 'tour-card';
  card.innerHTML = `
    <div class="tour-step"></div>
    <h3></h3>
    <p></p>
    <div class="tour-actions">
      <button type="button" class="btn tiny secondary" data-tour="skip">Пропустить</button>
      <button type="button" class="btn tiny secondary" data-tour="prev">Назад</button>
      <button type="button" class="btn tiny" data-tour="next">Далее</button>
    </div>`;
  document.body.appendChild(backdrop);
  document.body.appendChild(card);
  card.querySelector('[data-tour="skip"]').addEventListener('click', finishTour);
  card.querySelector('[data-tour="prev"]').addEventListener('click', () => {
    if (tourState && tourState.index > 0) showTourStep(tourState.index - 1);
  });
  card.querySelector('[data-tour="next"]').addEventListener('click', () => {
    if (!tourState) return;
    if (tourState.index >= TOUR_STEPS.length - 1) finishTour();
    else showTourStep(tourState.index + 1);
  });
}

async function showTourStep(index) {
  if (!tourState) return;
  tourState.index = index;
  const step = TOUR_STEPS[index];
  document.querySelectorAll('.tour-target').forEach((el) => el.classList.remove('tour-target'));
  if (step.tab && state.tab !== step.tab) {
    await switchTab(step.tab);
  }
  // Let the tab fade-in animation finish so the spotlight stacks above content.
  await delay(240);
  const target = step.selector ? document.querySelector(step.selector) : null;
  const backdrop = document.querySelector('.tour-backdrop');
  if (backdrop) backdrop.classList.toggle('dim', !target);
  if (target) {
    target.classList.add('tour-target');
    target.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }
  const card = document.querySelector('.tour-card');
  if (!card) return;
  card.querySelector('.tour-step').textContent = `Шаг ${index + 1} из ${TOUR_STEPS.length}`;
  card.querySelector('h3').textContent = step.title;
  card.querySelector('p').textContent = step.text;
  const prev = card.querySelector('[data-tour="prev"]');
  const next = card.querySelector('[data-tour="next"]');
  prev.disabled = index === 0;
  next.textContent = index === TOUR_STEPS.length - 1 ? 'Готово' : 'Далее';
}

function finishTour() {
  document.querySelectorAll('.tour-target').forEach((el) => el.classList.remove('tour-target'));
  const backdrop = document.querySelector('.tour-backdrop');
  const card = document.querySelector('.tour-card');
  if (backdrop) backdrop.remove();
  if (card) card.remove();
  tourState = null;
  markTourSeen();
  toast('Обучение можно открыть кнопкой «?» внизу слева', 'info');
}
