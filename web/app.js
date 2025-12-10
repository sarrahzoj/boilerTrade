const state = {
  users: [],
  assets: [],
  selectedUser: null,
  selectedAsset: null,
  marketSummary: null,
  orderBook: { bids: [], asks: [] },
  assetTrades: [],
  positions: [],
};

const qs = (sel) => document.querySelector(sel);
const qsa = (sel) => Array.from(document.querySelectorAll(sel));

async function api(path, opts = {}) {
  const res = await fetch(path, opts);
  const text = await res.text();
  let data;
  try { data = JSON.parse(text); } catch { data = text; }
  if (!res.ok) throw new Error(data.error || text || res.statusText);
  return data;
}

function renderUsers() {
  const container = qs('#user-list');
  container.innerHTML = '';
  state.users.forEach((u) => {
    const btn = document.createElement('button');
    btn.textContent = u.handle;
    btn.className = 'ghost';
    btn.onclick = () => { state.selectedUser = u; refreshSelectionInfo(); refreshAll(); toggleDebugSeed(); };
    if (state.selectedUser && state.selectedUser.id === u.id) btn.classList.add('selected');
    container.appendChild(btn);
  });
}

function renderAssets() {
  const table = qs('#assets-table');
  const rows = state.assets.map(a => `
    <tr data-id="${a.id}">
      <td>${a.symbol}</td>
      <td>${a.display_name}</td>
      <td>${a.current_index_value}</td>
    </tr>`).join('');
  table.innerHTML = `<table><thead><tr><th>Symbol</th><th>Name</th><th>Index</th></tr></thead><tbody>${rows}</tbody></table>`;
  qsa('#assets-table tr').forEach(tr => {
    tr.onclick = () => {
      const id = tr.getAttribute('data-id');
      state.selectedAsset = state.assets.find(a => a.id === id);
      refreshSelectionInfo();
      refreshMarketData();
      toggleDebugSeed();
    };
    if (state.selectedAsset && tr.getAttribute('data-id') === state.selectedAsset.id) {
      tr.classList.add('selected');
    }
  });
}

function refreshSelectionInfo() {
  const info = qs('#selection-info');
  if (state.selectedUser && state.selectedAsset) {
    info.textContent = `User: ${state.selectedUser.handle} | Asset: ${state.selectedAsset.symbol}`;
  } else if (state.selectedUser) {
    info.textContent = `User: ${state.selectedUser.handle} | Select an asset.`;
  } else if (state.selectedAsset) {
    info.textContent = `Asset: ${state.selectedAsset.symbol} | Select a user.`;
  } else {
    info.textContent = 'Select a user and asset to trade.';
  }
}

async function createUser() {
  const handle = qs('#handle').value.trim();
  if (!handle) return alert('Handle required');
  const user = await api('/users', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ handle }),
  });
  state.users.push({ id: user.id, handle: user.handle });
  state.selectedUser = { id: user.id, handle: user.handle };
  renderUsers();
  refreshSelectionInfo();
  await refreshAll();
}

async function loadUsers() {
  state.users = await api('/users');
  if (!state.selectedUser && state.users.length) {
    state.selectedUser = state.users[0];
  }
  renderUsers();
  refreshSelectionInfo();
  await refreshAll();
}

async function placeOrder() {
  if (!state.selectedUser || !state.selectedAsset) return alert('Select user and asset');
  const side = qs('#side').value;
  const price = parseFloat(qs('#price').value);
  const quantity = parseFloat(qs('#quantity').value);
  if (!price || !quantity) return alert('Enter price and quantity');
  const payload = { user_id: state.selectedUser.id, asset_id: state.selectedAsset.id, side, price, quantity };
  const res = await api('/orders', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  qs('#order-status').textContent = `Last order: ${side} ${quantity} ${state.selectedAsset.symbol} @ ${price} – ${res.order.status}`;
  console.log('order response', res);
  await refreshAll();
  await refreshMarketData();
}

async function seedPosition() {
  if (!state.selectedUser || !state.selectedAsset) return alert('Select user and asset');
  const qty = parseFloat(prompt('Quantity to seed', '10') || '0');
  const avg = state.selectedAsset.current_index_value || parseFloat(prompt('Avg price', '50') || '0');
  if (!qty || !avg) return;
  await api('/debug/seed_position', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ user_id: state.selectedUser.id, asset_id: state.selectedAsset.id, quantity: qty, avg_price: avg }),
  });
  await refreshAll();
  await refreshMarketData();
}

function tableHTML(rows, headers) {
  const head = `<tr>${headers.map(h => `<th>${h}</th>`).join('')}</tr>`;
  const body = rows.map(r => `<tr>${r.map(c => `<td>${c}</td>`).join('')}</tr>`).join('');
  return `<table><thead>${head}</thead><tbody>${body}</tbody></table>`;
}

async function refreshPortfolio() {
  if (!state.selectedUser) return;
  const data = await api(`/positions?user_id=${state.selectedUser.id}`);
  qs('#portfolio-summary').textContent = `Balance: ${data.points_balance.toFixed(2)}`;
  state.positions = data.positions || [];
  const posRows = state.positions.map(p => [p.asset_symbol, p.quantity.toFixed(2), p.avg_price.toFixed(2), plVsIndex(p).toFixed(2)]);
  qs('#positions-table').innerHTML = tableHTML(posRows, ['Asset', 'Qty', 'Avg Price', 'P/L vs index']);
  renderMyPosition();
}

async function refreshOrders() {
  if (!state.selectedUser) return;
  const orders = await api(`/orders?user_id=${state.selectedUser.id}`);
  const rows = orders.map(o => [
    o.asset_symbol || o.asset_name || o.asset_id.slice(0, 6) + '…',
    `<span class="badge ${o.side === 'BUY' ? 'buy' : 'sell'}">${o.side}</span>`,
    o.price.toFixed(2),
    o.quantity.toFixed(2),
    o.remaining_quantity.toFixed(2),
    statusBadge(o.status),
  ]);
  qs('#orders-table').innerHTML = tableHTML(rows, ['Asset', 'Side', 'Price', 'Qty', 'Remaining', 'Status']);
}

async function refreshTrades() {
  if (!state.selectedUser) return;
  const trades = await api(`/trades?user_id=${state.selectedUser.id}`);
  const rows = trades.map(t => [t.asset_symbol || t.asset_id.slice(0, 6) + '…', t.price.toFixed(2), t.quantity.toFixed(2), t.executed_at]);
  qs('#trades-table').innerHTML = tableHTML(rows, ['Asset', 'Price', 'Qty', 'Time']);
}

function statusBadge(status) {
  const cls = status === 'FILLED' ? 'filled' : status === 'PARTIALLY_FILLED' ? 'partial' : status === 'OPEN' ? 'open' : 'rejected';
  return `<span class="badge ${cls.toLowerCase()}">${status}</span>`;
}

async function refreshAll() {
  await Promise.all([
    refreshPortfolio(),
    refreshOrders(),
    refreshTrades(),
  ]);
}

function toggleDebugSeed() {
  const dbg = qs('#debug-seed');
  if (state.selectedUser && state.selectedAsset) dbg.classList.remove('hidden');
  else dbg.classList.add('hidden');
}

async function refreshMarketData() {
  if (!state.selectedAsset) return;
  const assetID = state.selectedAsset.id;
  state.marketSummary = await api(`/market_summary?asset_id=${assetID}`);
  state.orderBook = await api(`/orderbook?asset_id=${assetID}`);
  state.assetTrades = await api(`/asset_trades?asset_id=${assetID}&limit=50`);
  renderMarketHeader();
  renderOrderBook();
  renderAssetTrades();
  renderMyPosition();
}

function renderMarketHeader() {
  if (!state.selectedAsset) {
    qs('#mh-asset').textContent = 'Select an asset';
    qs('#mh-last').textContent = '–';
    qs('#mh-bid').textContent = '–';
    qs('#mh-ask').textContent = '–';
    qs('#mh-vol').textContent = '–';
    return;
  }
  qs('#mh-asset').textContent = `${state.selectedAsset.symbol} – ${state.selectedAsset.display_name}`;
  qs('#mh-last').textContent = fmtPrice(state.marketSummary?.last_trade_price);
  qs('#mh-bid').textContent = fmtPrice(state.marketSummary?.best_bid_price);
  qs('#mh-ask').textContent = fmtPrice(state.marketSummary?.best_ask_price);
  qs('#mh-vol').textContent = state.marketSummary ? state.marketSummary.total_volume.toFixed(2) : '–';
}

function renderOrderBook() {
  const wrap = qs('#orderbook');
  wrap.className = 'order-book';
  const bids = state.orderBook?.bids || [];
  const asks = state.orderBook?.asks || [];
  const bidRows = bids.map(b => `<tr class="bids"><td>${b.price.toFixed(2)}</td><td>${b.quantity.toFixed(2)}</td></tr>`).join('');
  const askRows = asks.map(a => `<tr class="asks"><td>${a.price.toFixed(2)}</td><td>${a.quantity.toFixed(2)}</td></tr>`).join('');
  wrap.innerHTML = `
    <table>
      <thead><tr><th colspan="2">Bids</th></tr></thead>
      <tbody>${bidRows || '<tr><td colspan="2">No bids</td></tr>'}</tbody>
    </table>
    <table>
      <thead><tr><th colspan="2">Asks</th></tr></thead>
      <tbody>${askRows || '<tr><td colspan="2">No asks</td></tr>'}</tbody>
    </table>
  `;
}

function renderAssetTrades() {
  const wrap = qs('#asset-trades');
  const trades = state.assetTrades || [];
  const rows = trades.map(t => {
    const side = t.buyer_id === state.selectedUser?.id ? 'BUY' : 'SELL';
    return `<tr><td>${fmtTime(t.executed_at)}</td><td>${side}</td><td>${t.price.toFixed(2)}</td><td>${t.quantity.toFixed(2)}</td></tr>`;
  }).join('');
  wrap.innerHTML = `<table><thead><tr><th>Time</th><th>Side</th><th>Price</th><th>Qty</th></tr></thead><tbody>${rows || '<tr><td colspan="4">No trades</td></tr>'}</tbody></table>`;
}

function renderMyPosition(positionsList) {
  const el = qs('#my-position');
  if (!state.selectedUser || !state.selectedAsset) {
    el.textContent = 'Select user and asset.';
    return;
  }
  const positions = positionsList || state.positions || [];
  const pos = positions.find(p => p.asset_id === state.selectedAsset.id);
  const qty = pos ? pos.quantity : 0;
  const avg = pos ? pos.avg_price : 0;
  const idx = state.selectedAsset.current_index_value || 0;
  const pl = ((idx - avg) * qty) || 0;
  el.innerHTML = `
    <div>Qty: ${qty.toFixed(2)}</div>
    <div>Avg price: ${avg.toFixed(2)}</div>
    <div>Index: ${idx.toFixed(2)}</div>
    <div>P/L vs index: ${pl.toFixed(2)}</div>
  `;
}

function fmtPrice(p) {
  if (p === null || p === undefined) return '–';
  return Number(p).toFixed(2);
}
function fmtTime(t) {
  return new Date(t).toLocaleTimeString();
}

function plVsIndex(pos) {
  const asset = state.assets.find(a => a.id === pos.asset_id);
  if (!asset) return 0;
  return (asset.current_index_value - pos.avg_price) * pos.quantity;
}

async function init() {
  qs('#createUserBtn').onclick = () => createUser().catch(alert);
  qs('#submitOrderBtn').onclick = () => placeOrder().catch(err => qs('#order-status').textContent = err.message);
  qs('#seedPositionBtn').onclick = () => seedPosition().catch(alert);

  state.assets = await api('/assets');
  renderAssets();
  refreshSelectionInfo();
  await loadUsers();
  await refreshMarketData();
}

init().catch(err => alert(err.message));
