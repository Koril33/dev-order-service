'use strict';

const $ = (selector, parent = document) => parent.querySelector(selector);
const all = (selector, parent = document) => [...parent.querySelectorAll(selector)];
const money = n => '¥' + Number(n).toLocaleString('zh-CN');
const text = (tag, value) => {
  const node = document.createElement(tag);
  node.textContent = value;
  return node;
};

let toastTimer;
function notice(message) {
  const dialog = $('dialog[open]');
  if (dialog) {
    const line = $('[role=status]', dialog) || text('p', '');
    line.setAttribute('role', 'status');
    line.textContent = message;
    dialog.append(line);
    return;
  }
  clearTimeout(toastTimer);
  $('#toast').textContent = message;
  toastTimer = setTimeout(() => $('#toast').textContent = '', 3500);
}

function read(key) {
  try { return sessionStorage.getItem(key); } catch { return null; }
}
function store(key, value) {
  try { sessionStorage.setItem(key, value); }
  catch { notice('浏览器无法保存会话数据'); }
}

// 商品与订单目前只有商品名这一共同字段，统一用它选择本地示意图。
const photos = [
  [/耳机/, [13, 12, 21]], [/键盘/, [5]], [/相机/, [3]], [/灯/, [4]],
  [/杯|瓶/, [7]], [/手表|腕表/, [2, 14]], [/电子|数码/, [2, 15, 3, 5, 12, 13, 14]],
  [/家居/, [4, 16, 7]], [/图书|书籍/, [10]], [/食品|咖啡/, [11]],
  [/服装|运动|鞋/, [17, 20, 8, 19, 23]], [/出行/, [7, 2, 14]]
];
function decorate(root) {
  for (const img of all('[data-photo]', root)) {
    const name = img.dataset.photo;
    const group = photos.find(([re]) => re.test(name)) || photos.find(([re]) => re.test(img.dataset.category));
    const ids = group ? group[1] : [13, 3, 7, 2, 4, 20, 5, 16];
    const hash = Array.from(name).reduce((n, c) => (n * 31 + c.codePointAt(0)) >>> 0, 0);
    const id = ids[hash % ids.length];
    img.src = '/static/images/' + id + '.jpg';
    img.style.objectPosition = id === 13 ? '50% 68%' : id === 3 ? '50% 60%' : 'center';
  }
  all('[data-money]', root).forEach(el => el.textContent = money(el.dataset.money));
}
decorate(document);

async function getPage(path) {
  const response = await fetch(path, {cache: 'no-store', signal: AbortSignal.timeout(8000)});
  if (!response.ok || response.redirected) throw new Error('无法读取页面');
  return new DOMParser().parseFromString(await response.text(), 'text/html');
}

function openDialog(id) {
  const dialog = document.getElementById(id);
  $('[role=status]', dialog)?.remove();
  dialog.showModal();
}
document.addEventListener('click', async event => {
  const b = event.target.closest('button,a');
  if (!b) return;
  const d = b.dataset;
  if (d.open) openDialog(d.open);
  if ('close' in d) b.closest('dialog').close();
  if (d.pending) notice(d.pending + '功能待后端接入，未提交修改。');
  if (d.sum) $('#recharge input').value = d.sum;
  if ('recharge' in d) store('return-order', d.recharge || location.pathname);
  if (b.getAttribute('href') === '/logout') store('return-order', '');
  if (d.copy) {
    try { await navigator.clipboard.writeText(d.copy); notice('已复制订单号'); }
    catch { window.prompt('请复制订单号', d.copy); }
  }
});
document.addEventListener('submit', e => {
  const f = e.target;
  if (e.defaultPrevented || f.method !== 'post') return;
  if (f.dataset.busy || (f.dataset.confirm && !confirm(f.dataset.confirm))) {
    e.preventDefault();
    return;
  }
  f.dataset.busy = '1';
  if (e.submitter) e.submitter.disabled = true;
});
window.addEventListener('pageshow', e => {
  if (e.persisted) location.reload();
});

if ($('#reveal')) {
  $('#reveal').onchange = e => $('input[name=password]').type = e.target.checked ? 'text' : 'password';
  if (location.pathname === '/register') {
    $('[data-auth-title]').textContent = '创建账户';
    $('[data-auth-submit]').textContent = '注册并登录';
    $('[data-switch]').textContent = '已有账户，去登录';
    $('[data-switch]').href = '/login';
  }
}
if ($('#back-order')) {
  const path = read('return-order');
  if (/^\/orders\/[a-zA-Z0-9-]+$/.test(path)) {
    $('#back-order').hidden = false;
    $('#back-order').href = path;
  }
  if (location.hash === '#recharge') openDialog('recharge');
  getPage('/orders').then(doc => {
    const cards = all('article', doc).slice(0, 3);
    if (cards.length) {
      $('[data-recent]').replaceChildren(...cards);
      decorate($('[data-recent]'));
    }
  }).catch(() => {});
}

// 购物车仅保留浏览器内的商品引用，提交时使用后端现有的单商品表单。
if ($('#cart')) {
  const key = 'cart:' + $('header').dataset.user;
  const cart = JSON.parse(read(key) || '{}');
  function paint() {
    const items = Object.values(cart);
    $('#count').textContent = items.reduce((sum, x) => sum + x.quantity, 0);
    const container = $('#cart-items');
    container.replaceChildren();
    if (!items.length) container.append(text('p', '购物车还是空的'));
    for (const x of items) {
      const row = text('div', '');
      row.className = 'stack cart-line';
      const info = text('div', '');
      info.className = 'spread';
      info.append(text('strong', x.name), text('b', money(x.price * x.quantity)));
      const actions = text('div', '');
      actions.className = 'row';
      const a = text('a', '去结算');
      a.className = 'btn primary';
      a.href = '/products/' + encodeURIComponent(x.item) + '?quantity=' + x.quantity;
      for (const change of [-1, 1]) {
        const step = text('button', change === 1 ? '+' : '−');
        step.disabled = x.quantity + change < 1 || x.quantity + change > x.cap;
        step.onclick = () => {
          x.quantity += change;
          store(key, JSON.stringify(cart));
          paint();
        };
        if (change === 1) actions.append(text('span', x.quantity));
        actions.append(step);
      }
      const remove = text('button', '移除');
      remove.className = 'plain';
      remove.onclick = () => { delete cart[x.item]; store(key, JSON.stringify(cart)); paint(); };
      actions.append(remove, a);
      row.append(info, actions);
      container.append(row);
    }
    if (items.length) container.append(text('strong', '合计　' + money(items.reduce((sum,x) => sum + x.price * x.quantity, 0))));
  }
  paint();
  $('#cart-checkout').onclick = () => {
    const items = Object.values(cart);
    if (!items.length) { notice('购物车是空的'); return; }
    const f = document.createElement('form');
    f.method = 'post';
    f.action = '/orders';
    const a = document.createElement('input'); a.type = 'hidden'; a.name = 'items';
    a.value = JSON.stringify(items.map(x => ({ product_id: +x.item, quantity: x.quantity })));
    const b = document.createElement('input'); b.type = 'hidden'; b.name = 'idempotency_key';
    b.value = crypto.randomUUID ? crypto.randomUUID() : Date.now() + '-' + Math.random();
    f.append(a, b);
    document.body.append(f);
    f.submit();
  };
  const input = $('#qty');
  function quantity() {
    const n = input ? Math.max(1, Math.min(+input.max, Math.trunc(+input.value) || 1)) : 1;
    if (input) {
      input.value = n;
      $('#total').textContent = money(n * $('.detail').dataset.price);
    }
    return n;
  }
  if (input) {
    input.value = new URLSearchParams(location.search).get('quantity') || 1;
    quantity();
    input.onchange = quantity;
    input.oninput = () => {
      if (input.validity.valid) $('#total').textContent = money(input.value * $('.detail').dataset.price);
    };
    all('[data-step]').forEach(b => b.onclick = () => { input.value = +input.value + +b.dataset.step; quantity(); });
  }
  all('[data-buy],[data-add]').forEach(b => b.onclick = () => {
    const node = b.closest('[data-item]');
    const x = node.dataset;
    const n = quantity();
    if ('add' in b.dataset) {
      const cap = x.saleItem === 'true' ? 1 : +x.stock;
      cart[x.item] = {name:x.name, item:x.item, price:+x.price, cap, quantity:Math.min(cap, (cart[x.item]?.quantity || 0) + n)};
      store(key, JSON.stringify(cart));
      paint();
      openDialog('cart');
      return;
    }
    const form = $('#checkout form');
    form.elements.product_id.value = x.item;
    form.elements.quantity.value = n;
    form.elements.idempotency_key.value = (crypto.randomUUID ? crypto.randomUUID() : Date.now() + '-' + Math.random());
    $('img', form).src = $('img', node).src;
    $('h3', form).textContent = x.name;
    $('small', form).textContent = money(x.price) + ' × ' + n;
    $('.big', form).textContent = money(n * x.price);
    openDialog('checkout');
  });
}
if ($('.sort')) {
  const sort = $('.sort');
  sort.value = sort.dataset.value;
  sort.onchange = () => {
    const url = new URL(location.href);
    url.searchParams.set('sort', sort.value);
    url.searchParams.delete('page');
    location.assign(url);
  };
}

function syncView() {
  const hash = location.hash;
  const path = location.pathname === '/' ? '/products' : location.pathname;
  const active = path.startsWith('/orders/') ? '/orders' : path.startsWith('/products/') ? '/products' : path;
  all('nav a,aside a').forEach(a => {
    const target = active + (['#sale','#stock','#events','#orders'].includes(hash) ? hash : '');
    a.classList.toggle('active', a.getAttribute('href') === target);
  });
  all('[data-page]').forEach(a => {
    const url = new URL(location.href);
    url.searchParams.set('page', a.dataset.page);
    if (url.hash.startsWith('#edit') || url.hash === '#new') url.hash = '';
    a.href = url;
  });
  if ($('#catalog')) {
    const sale = hash === '#sale';
    all('[data-normal]').forEach(el => el.textContent = sale ? el.dataset.sale : el.dataset.normal);
    all('.filters a').forEach(a => a.hash = sale ? 'sale' : '');
    all('.card').forEach(el => el.hidden = sale && el.dataset.saleItem !== 'true');
    $('#no-products').hidden = !!$('.card:not([hidden])');
  }
  if ($('#overview')) {
    $('#overview').hidden = hash === '#orders';
    $('#admin-orders').hidden = hash !== '#orders';
  }
  if ($('#editor')) showGoods(hash);
}
window.addEventListener('hashchange', syncView);

if ($('#live')) {
  const live = $('#live');
  const state = live.dataset.status;
  let deadline = Date.now() + Number(live.dataset.remain) * 1000;
  function updateClock() {
    const seconds = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
    $('#time').textContent = seconds ? [Math.floor(seconds / 60), seconds % 60].map(n => String(n).padStart(2,'0')).join(':') : '正在确认状态';
    $('#pay').disabled = !seconds || !!$('#pay').form.dataset.busy;
  }
  async function poll() {
    if (!document.hidden) {
      try {
        const doc = await getPage(location.pathname + '/status');
        const fresh = $('#live', doc);
        if (!fresh) throw new Error('未获取状态');
        if (fresh.dataset.status !== state) return location.reload();
        deadline = Date.now() + Number(fresh.dataset.remain) * 1000;
        $('#refresh-note').hidden = true;
      } catch { $('#refresh-note').hidden = false; }
    }
    setTimeout(poll, 2000);
  }
  if (state === 'CREATED') {
    updateClock();
    setInterval(updateClock, 500);
    getPage('/me').then(doc => {
      const balance = $('#balance', doc);
      if (!balance) return;
      const amount = Number(balance.dataset.money);
      const due = Number($('.big[data-money]').dataset.money) - amount;
      $('[data-recharge]').textContent = money(amount) + ' · 充值';
      if (due > 0) $('[data-recharge]').textContent = money(amount) + '（还差 ' + money(due) + '）· 充值';
    }).catch(() => {});
  }
  if (state === 'CREATED' || state === 'PAID') setTimeout(poll, 2000);
}

if ($('#overview')) {
  all('#admin-orders .tabs button').forEach(b => b.onclick = () => {
    $('#admin-orders .active')?.classList.remove('active');
    b.classList.add('active');
  });
  getPage('/admin/products').then(doc => {
    $('#product-count').textContent = $('#goods', doc).dataset.count;
    const rows = all('tbody tr', doc).slice(0, 5).map(row => {
      const a = $('a', row);
      a.append(text('small', money(row.dataset.price) + ' · 库存 ' + row.dataset.stock));
      return a;
    });
    $('#latest').replaceChildren(...(rows.length ? rows : ['暂无商品']));
    decorate($('#latest'));
  }).catch(() => $('#latest').textContent = '无法读取商品，请刷新重试');
}

function previewImage(file) {
  if (!file || !['image/png','image/jpeg','image/webp'].includes(file.type) || file.size > 2097152) {
    notice('请选择 2 MB 以内的 PNG、JPG 或 WebP 图片');
    return null;
  }
  const img = new Image();
  img.alt = '图片预览';
  img.src = URL.createObjectURL(file);
  img.onload = () => URL.revokeObjectURL(img.src);
  img.onerror = () => { URL.revokeObjectURL(img.src); notice('图片读取失败'); };
  return img;
}
if ($('#brand-settings')) {
  let logo;
  function preview() {
    const name = $('#shop-name').value.trim() || '商城';
    const mode = $('#mode').value;
    all('.sticky .brand').forEach(el => {
      el.replaceChildren();
      if (logo && mode !== '纯文字') el.append(logo.cloneNode());
      if (!logo || mode !== '仅标识') el.append(text('span', name));
    });
    $('#brand-title').textContent = name + ' · 全部商品';
  }
  $('#shop-name').oninput = $('#mode').onchange = preview;
  $('#logo').onchange = e => {
    const img = previewImage(e.target.files[0]);
    if (img) img.onload = () => { logo = img; preview(); };
  };
  $('#remove-logo').onclick = () => {
    if (logo) URL.revokeObjectURL(logo.src);
    logo = null;
    $('#logo').value = '';
    preview();
  };
  $('#reset-brand').onclick = () => {
    $('#shop-name').value = '商城';
    $('#mode').selectedIndex = 0;
    $('#remove-logo').click();
  };
  preview();
}

function filterGoods() {
  const stock = location.hash === '#stock';
  const sale = location.hash === '#events';
  $('#goods h1').textContent = stock ? '库存管理' : sale ? '秒杀活动' : '商品管理';
  for (const row of all('tbody tr')) {
    const x = row.dataset;
    row.hidden = (sale && x.saleItem !== 'true') || ($('#low').checked && x.stock >= 10)
      || ($('#category').value && x.category !== $('#category').value)
      || !x.name.includes($('#filter').value.trim());
    $('td:last-child a', row).hidden = stock;
    $('[data-adjust]', row).hidden = !stock;
  }
  $('#no-rows').hidden = !!$('tbody tr:not([hidden])');
}
function showGoods(hash) {
  const form = $('#editor');
  const row = all('tbody tr').find(el => hash === '#edit-' + el.dataset.item);
  $('#goods').hidden = !!row || hash === '#new';
  form.hidden = !$('#goods').hidden;
  if (form.hidden) return filterGoods();
  form.reset();
  form.dataset.edit = row ? 'yes' : '';
  $('#gallery').replaceChildren();
  $('#editor h1').textContent = row ? '编辑商品' : '添加商品';
  $('#publish').textContent = row ? '保存修改' : '保存并上架';
  if (row) {
    for (const field of ['name','price','stock','category']) form.elements[field].value = row.dataset[field];
    form.elements.description.value = row.dataset.description || '';
    form.elements.seckill_price.value = row.dataset.seckillPrice || '';
    form.elements.seckill_start_at.value = row.dataset.seckillStart || '';
    form.elements.seckill_end_at.value = row.dataset.seckillEnd || '';
    form.elements.is_seckill.checked = row.dataset.saleItem === 'true';
    form.elements.visibility.value = row.dataset.status || 'live';
    form.action = '/admin/products/' + row.dataset.item + '/update';
    $('#gallery').append($('img', row).cloneNode());
  } else {
    form.action = '/admin/products';
  }
  $('#campaign').hidden = !form.elements.is_seckill.checked;
  scrollTo(0,0);
}
if ($('#editor')) {
  const form = $('#editor');
  const categories = new Set(all('tbody tr').map(r => r.dataset.category));
  for (const c of categories) {
    $('#category').add(new Option(c, c));
    $('#categories').append(new Option(c, c));
  }
  $('#filter').oninput = $('#category').onchange = $('#low').onchange = filterGoods;
  form.elements.is_seckill.onchange = e => $('#campaign').hidden = !e.target.checked;
  $('#uploads').onchange = e => {
    for (const file of e.target.files) {
      const img = previewImage(file);
      if (img) $('#gallery').append(img);
    }
  };
  $('#draft').onclick = () => {
    form.elements.visibility.value = 'draft';
    form.requestSubmit();
  };
  all('[data-adjust]').forEach(b => b.onclick = () => {
    const x = b.closest('tr').dataset;
    $('#stock p').textContent = x.name + ' · 当前库存 ' + x.stock;
    $('#stock input').value = x.stock;
    $('#stock form').action = '/admin/products/' + x.item + '/stock';
    openDialog('stock');
  });
}
syncView();
