'use strict';

    /* Базовый префикс API: пустая строка — запросы идут на тот же origin. */
    const API_BASE = '';

    const ENDPOINTS = {
      login: '/api/v1/auth/login',
      register: '/api/v1/auth/register',
      drops: '/api/v1/drops',
      meStats: '/api/v1/me/stats',
      meClaims: '/api/v1/me/claims',
      analyticsTags: '/api/v1/analytics/tags'
    };

    const state = {
      user: null,
      drops: [],
      tagFilter: '',
      myStats: null,
      myClaims: [],
      reservations: {},
      lastCodes: {},
      activeTab: 'showcase',
      authModal: { open: false, mode: 'login' },
      adminAnalytics: []
    };

    let dropsStatus = 'idle'; // idle | loading | error | ready
    let myStatus = 'idle';    // idle | loading | ready | guest
    const dom = {};

    function byId(id) {
      return document.getElementById(id);
    }

    function el(tagName, className, text) {
      const node = document.createElement(tagName);
      if (className) node.className = className;
      if (text !== undefined && text !== null) node.textContent = text;
      return node;
    }

    function makeButton(label, className, data) {
      const button = el('button', className, label);
      button.type = 'button';
      if (data) {
        Object.keys(data).forEach(key => {
          const value = data[key];
          if (value !== undefined && value !== null) button.dataset[key] = String(value);
        });
      }
      return button;
    }

    function on(element, type, handler) {
      if (element) element.addEventListener(type, handler);
    }

    function asString(value, fallback = '') {
      if (typeof value === 'string') return value;
      if (typeof value === 'number' || typeof value === 'boolean') return String(value);
      return fallback;
    }

    function asNumber(value, fallback = 0) {
      if (typeof value === 'number' && Number.isFinite(value)) return value;
      const parsed = Number.parseInt(String(value === null || value === undefined ? '' : value), 10);
      return Number.isFinite(parsed) ? parsed : fallback;
    }

    function unwrap(payload) {
      if (payload && typeof payload === 'object' && payload.data && typeof payload.data === 'object') {
        return payload.data;
      }
      return payload;
    }

    function extractList(payload) {
      if (Array.isArray(payload)) return payload;
      if (!payload || typeof payload !== 'object') return [];
      const keys = ['items', 'claims', 'drops', 'results', 'data', 'list', 'tags'];
      for (let index = 0; index < keys.length; index += 1) {
        if (Array.isArray(payload[keys[index]])) return payload[keys[index]];
      }
      return [];
    }

    function extractToken(payload) {
      if (!payload || typeof payload !== 'object') return '';
      const nested = payload.data && typeof payload.data === 'object' ? payload.data : null;
      const candidates = [
        payload.token,
        payload.access_token,
        payload.accessToken,
        nested ? nested.token : undefined,
        nested ? nested.access_token : undefined
      ];
      for (let index = 0; index < candidates.length; index += 1) {
        const value = candidates[index];
        if (typeof value === 'string' && value.trim()) return value.trim();
      }
      return '';
    }

    function extractEmail(payload) {
      if (!payload || typeof payload !== 'object') return '';
      const nested = payload.data && typeof payload.data === 'object' ? payload.data : null;
      const nestedUser = payload.user && typeof payload.user === 'object' ? payload.user : null;
      const nestedDataUser = nested && nested.user && typeof nested.user === 'object' ? nested.user : null;
      const candidates = [
        payload.email,
        nestedUser ? nestedUser.email : undefined,
        nested ? nested.email : undefined,
        nestedDataUser ? nestedDataUser.email : undefined
      ];
      for (let index = 0; index < candidates.length; index += 1) {
        const value = candidates[index];
        if (typeof value === 'string' && value.trim()) return value.trim();
      }
      return '';
    }

    function pickPromoCode(payload) {
      if (!payload || typeof payload !== 'object') return '';
      const sources = [payload, payload.data, payload.reservation, payload.claim];
      const keys = ['promo_code', 'promoCode', 'code'];
      for (let sourceIndex = 0; sourceIndex < sources.length; sourceIndex += 1) {
        const source = sources[sourceIndex];
        if (!source || typeof source !== 'object') continue;
        for (let keyIndex = 0; keyIndex < keys.length; keyIndex += 1) {
          const value = source[keys[keyIndex]];
          if (typeof value === 'string' && value.trim()) return value.trim();
        }
      }
      return '';
    }

    function normalizeTags(value) {
      if (!Array.isArray(value)) return [];
      const result = [];
      value.forEach(item => {
        let tag = '';
        if (typeof item === 'string') {
          tag = item.trim();
        } else if (item && typeof item === 'object' && typeof item.tag === 'string') {
          tag = item.tag.trim();
        }
        if (tag && result.indexOf(tag) === -1) result.push(tag);
      });
      return result;
    }

    function toTimestamp(value) {
      if (value === null || value === undefined || value === '') return NaN;
      if (typeof value === 'number') {
        return value > 1e12 ? value : value * 1000;
      }
      const text = String(value).trim();
      if (/^\d+$/.test(text)) {
        const numeric = Number(text);
        return numeric > 1e12 ? numeric : numeric * 1000;
      }
      return Date.parse(text);
    }

    function formatDate(value) {
      const timestamp = toTimestamp(value);
      if (!Number.isFinite(timestamp)) return '—';
      try {
        return new Intl.DateTimeFormat('ru-RU', {
          day: '2-digit',
          month: '2-digit',
          year: 'numeric',
          hour: '2-digit',
          minute: '2-digit'
        }).format(new Date(timestamp));
      } catch (error) {
        return new Date(timestamp).toLocaleString('ru-RU');
      }
    }

    function formatCountdown(milliseconds) {
      const totalSeconds = Math.max(0, Math.ceil(milliseconds / 1000));
      const minutes = String(Math.floor(totalSeconds / 60)).padStart(2, '0');
      const seconds = String(totalSeconds % 60).padStart(2, '0');
      return minutes + ':' + seconds;
    }

    function showToast(message, type = 'success') {
      if (!dom.toastContainer) return;
      const toast = el(
        'div',
        'toast ' + (type === 'error' ? 'toast--error' : 'toast--success'),
        asString(message, 'Готово')
      );
      toast.setAttribute('role', 'status');
      dom.toastContainer.appendChild(toast);
      window.setTimeout(() => {
        if (toast.parentNode) toast.parentNode.removeChild(toast);
      }, 3000);
    }

    async function apiFetch(endpoint, method = 'GET', body = null, isAdmin = false) {
      const headers = { Accept: 'application/json' };

      if (isAdmin) {
        const adminToken = localStorage.getItem('adminToken');
        if (adminToken) headers['X-Admin-Token'] = adminToken;
      } else {
        const token = localStorage.getItem('token');
        if (token) headers.Authorization = 'Bearer ' + token;
      }

      const options = { method: method, headers: headers };
      if (body !== null) {
        headers['Content-Type'] = 'application/json';
        options.body = JSON.stringify(body);
      }

      let response;
      try {
        response = await fetch(API_BASE + endpoint, options);
      } catch (networkError) {
        const message = 'Сеть недоступна. Проверьте соединение';
        showToast(message, 'error');
        throw new Error(message);
      }

      if (response.status === 401 && !isAdmin) {
        handleUnauthorized();
        throw new Error('Сессия истекла. Войдите снова');
      }

      if (!response.ok) {
        let errorMessage = 'Ошибка запроса (' + response.status + ')';
        try {
          const text = await response.text();
          if (text) {
            try {
              const data = JSON.parse(text);
              const message = data && (data.message || data.error);
              if (typeof message === 'string' && message.trim()) {
                errorMessage = message.trim();
              }
            } catch (parseError) {
              errorMessage = text.trim() || errorMessage;
            }
          }
        } catch (readError) {
          /* тело ответа недоступно — оставляем сообщение по умолчанию */
        }
        showToast(errorMessage, 'error');
        throw new Error(errorMessage);
      }

      if (response.status === 204) return null;

      const text = await response.text();
      if (!text) return null;
      try {
        return JSON.parse(text);
      } catch (parseError) {
        return text;
      }
    }

    function handleUnauthorized() {
      const hadSession = Boolean(state.user || localStorage.getItem('token'));
      localStorage.removeItem('token');
      localStorage.removeItem('user');
      localStorage.removeItem('email');
      clearAllTimers();
      state.reservations = {};
      state.lastCodes = {};
      state.user = null;
      state.myStats = null;
      state.myClaims = [];
      myStatus = 'idle';
      render();
      if (hadSession) showToast('Сессия истекла. Войдите снова', 'error');
    }

    function readStoredEmail() {
      const email = localStorage.getItem('email');
      if (email) return email;
      const rawUser = localStorage.getItem('user');
      if (!rawUser) return '';
      try {
        const parsed = JSON.parse(rawUser);
        return asString(parsed && parsed.email, '');
      } catch (error) {
        return '';
      }
    }

    function hasAdminToken() {
      return Boolean(localStorage.getItem('adminToken'));
    }

    /* ---------- Таймеры броней ---------- */
    function clearAllTimers() {
      Object.keys(state.reservations).forEach(dropId => {
        const reservation = state.reservations[dropId];
        if (reservation && reservation.intervalId) {
          clearInterval(reservation.intervalId);
          reservation.intervalId = null;
        }
      });
    }

    function clearReservation(dropId) {
      const reservation = state.reservations[dropId];
      if (reservation && reservation.intervalId) clearInterval(reservation.intervalId);
      delete state.reservations[dropId];
    }

    function pruneReservations() {
      const now = Date.now();
      Object.keys(state.reservations).forEach(dropId => {
        const reservation = state.reservations[dropId];
        if (!reservation || !Number.isFinite(reservation.expiresAt) || reservation.expiresAt <= now) {
          clearReservation(dropId);
        }
      });
    }

    function findCard(dropId) {
      if (!dom.dropsGrid) return null;
      const target = String(dropId);
      const cards = dom.dropsGrid.querySelectorAll('[data-drop-id]');
      for (let index = 0; index < cards.length; index += 1) {
        if (cards[index].dataset.dropId === target) return cards[index];
      }
      return null;
    }

    function updateTimerNode(dropId, remaining) {
      const card = findCard(dropId);
      const timerNode = card ? card.querySelector('[data-role="timer"]') : null;
      if (timerNode) timerNode.textContent = formatCountdown(remaining);
    }

    function startTimer(dropId) {
      const reservation = state.reservations[dropId];
      if (!reservation) return;

      if (reservation.intervalId) {
        clearInterval(reservation.intervalId);
        reservation.intervalId = null;
      }

      const tick = () => {
        const current = state.reservations[dropId];
        if (!current) {
          if (reservation.intervalId) clearInterval(reservation.intervalId);
          return;
        }

        const remaining = current.expiresAt - Date.now();
        if (remaining <= 0) {
          if (current.intervalId) clearInterval(current.intervalId);
          clearReservation(dropId);
          updateCard(dropId);
          showToast('Бронь истекла. Забронируйте дроп заново', 'error');
          return;
        }

        updateTimerNode(dropId, remaining);
      };

      reservation.intervalId = window.setInterval(tick, 1000);
      tick();
    }

    function syncTimers() {
      if (state.activeTab !== 'showcase') {
        clearAllTimers();
        return;
      }
      Object.keys(state.reservations).forEach(dropId => {
        const reservation = state.reservations[dropId];
        if (!reservation) return;
        if (!findCard(dropId)) return;
        if (!reservation.intervalId) startTimer(dropId);
      });
    }

    async function runLocked(button, task) {
      if (button && button.dataset.pending === '1') return;
      if (button) {
        button.dataset.pending = '1';
        button.disabled = true;
      }
      try {
        await task();
      } catch (error) {
        /* apiFetch уже показал сообщение об ошибке */
      } finally {
        if (button && button.isConnected) {
          delete button.dataset.pending;
          button.disabled = false;
        }
      }
    }

    /* ---------- Рендер карточек дропов ---------- */
    function normalizeDrop(raw) {
      if (!raw || typeof raw !== 'object') return null;
      const rawId = raw.id !== undefined ? raw.id : (raw.drop_id !== undefined ? raw.drop_id : raw.dropId);
      if (rawId === undefined || rawId === null || rawId === '') return null;
      return {
        id: String(rawId),
        title: asString(raw.title, '').trim() || 'Без названия',
        description: asString(raw.description, '').trim(),
        tags: normalizeTags(raw.tags),
        totalCount: Math.max(0, asNumber(raw.total_count !== undefined ? raw.total_count : raw.totalCount, 0)),
        remainingCount: Math.max(0, asNumber(raw.remaining_count !== undefined ? raw.remaining_count : raw.remainingCount, 0)),
        startsAt: raw.starts_at !== undefined ? raw.starts_at : (raw.startsAt !== undefined ? raw.startsAt : null),
        endsAt: raw.ends_at !== undefined ? raw.ends_at : (raw.endsAt !== undefined ? raw.endsAt : null)
      };
    }

    function createDateItem(label, value) {
      const item = el('div', 'date');
      item.appendChild(el('span', 'date__label', label));
      item.appendChild(el('span', 'date__value', formatDate(value)));
      return item;
    }

    function createProgress(drop) {
      const wrap = el('div', 'progress');
      const total = drop.totalCount;
      const remaining = drop.remainingCount;
      const percent = total > 0 ? Math.min(100, Math.max(0, (remaining / total) * 100)) : 0;

      const meta = el('div', 'progress__meta');
      meta.appendChild(el('span', 'progress__label', total > 0 ? 'Осталось ' + remaining + ' из ' + total : 'Осталось ' + remaining));
      meta.appendChild(el('span', 'progress__percent', total > 0 ? Math.round(percent) + '%' : '—'));

      const track = el('div', 'progress__track');
      track.setAttribute('role', 'progressbar');
      track.setAttribute('aria-valuemin', '0');
      track.setAttribute('aria-valuemax', String(total > 0 ? total : remaining));
      track.setAttribute('aria-valuenow', String(remaining));

      const bar = el('div', 'progress__bar');
      bar.style.width = percent + '%';
      track.appendChild(bar);

      wrap.appendChild(meta);
      wrap.appendChild(track);
      return wrap;
    }

    function createPromoBox(labelText, code) {
      const box = el('div', 'promo');
      box.appendChild(el('span', 'promo__label', labelText));
      box.appendChild(el('code', 'promo__value', code));
      box.appendChild(makeButton('Копировать', 'btn btn--sm', { action: 'copy', code: code }));
      return box;
    }

    function renderCardCode(card, dropId) {
      const slot = card.querySelector('[data-role="code-slot"]');
      if (!slot) return;
      slot.replaceChildren();

      const received = state.lastCodes[dropId];
      if (received) {
        slot.appendChild(createPromoBox('Ваш промокод', received));
        return;
      }

      const reservation = state.reservations[dropId];
      if (reservation && reservation.promoCode) {
        slot.appendChild(createPromoBox('Промокод забронирован', reservation.promoCode));
      }
    }

    function renderCardActions(card, dropId) {
      const actions = card.querySelector('[data-role="actions"]');
      if (!actions) return;
      actions.replaceChildren();

      const stale = state.reservations[dropId];
      if (stale && stale.expiresAt <= Date.now()) {
        if (stale.intervalId) clearInterval(stale.intervalId);
        delete state.reservations[dropId];
      }

      const reservation = state.reservations[dropId];
      if (reservation) {
        const row = el('div', 'reservation');
        row.appendChild(el('span', 'reservation__label', 'Бронь истекает через'));

        const timer = el('span', 'timer', formatCountdown(reservation.expiresAt - Date.now()));
        timer.dataset.role = 'timer';
        timer.dataset.dropId = dropId;
        row.appendChild(timer);

        actions.appendChild(row);
        actions.appendChild(makeButton('Подтвердить бронь', 'btn btn--primary', { action: 'confirm', dropId: dropId }));
        return;
      }

      actions.appendChild(makeButton('Забронировать на 2 мин', 'btn btn--primary', { action: 'reserve', dropId: dropId }));
      actions.appendChild(makeButton('Забрать', 'btn', { action: 'claim', dropId: dropId }));
    }

    function createDropCard(drop) {
      const card = el('article', 'card');
      card.dataset.dropId = drop.id;

      card.appendChild(el('h3', 'card__title', drop.title));
      card.appendChild(el('p', 'card__desc', drop.description || 'Описание не указано'));

      if (drop.tags.length) {
        const tags = el('div', 'tags');
        drop.tags.forEach(tag => tags.appendChild(el('span', 'tag', tag)));
        card.appendChild(tags);
      }

      card.appendChild(createProgress(drop));

      const dates = el('div', 'card__dates');
      dates.appendChild(createDateItem('Начало', drop.startsAt));
      dates.appendChild(createDateItem('Окончание', drop.endsAt));
      card.appendChild(dates);

      const codeSlot = el('div', 'card__code');
      codeSlot.dataset.role = 'code-slot';
      card.appendChild(codeSlot);

      const actions = el('div', 'card__actions');
      actions.dataset.role = 'actions';
      card.appendChild(actions);

      renderCardCode(card, drop.id);
      renderCardActions(card, drop.id);
      return card;
    }

    function updateCard(dropId) {
      const card = findCard(dropId);
      if (!card) return;
      renderCardCode(card, dropId);
      renderCardActions(card, dropId);
    }

    function emptyDropsMessage() {
      if (dropsStatus === 'loading' || dropsStatus === 'idle') return 'Загружаем дропы…';
      if (dropsStatus === 'error') return 'Не удалось загрузить дропы. Проверьте соединение и попробуйте снова.';
      if (state.tagFilter) return 'По тегу «' + state.tagFilter + '» ничего не найдено. Попробуйте сбросить фильтр.';
      return 'Пока нет активных дропов.';
    }

    function renderDrops() {
      if (!dom.dropsGrid || !dom.dropsEmpty) return;

      pruneReservations();
      dom.dropsGrid.replaceChildren();

      if (!state.drops.length) {
        dom.dropsGrid.hidden = true;
        dom.dropsEmpty.hidden = false;
        dom.dropsEmpty.textContent = emptyDropsMessage();
        syncTimers();
        return;
      }

      dom.dropsEmpty.hidden = true;
      dom.dropsGrid.hidden = false;

      const fragment = document.createDocumentFragment();
      state.drops.forEach(drop => fragment.appendChild(createDropCard(drop)));
      dom.dropsGrid.appendChild(fragment);
      syncTimers();
    }

    async function loadDrops() {
      const tag = state.tagFilter.trim();
      const endpoint = ENDPOINTS.drops + (tag ? '?tag=' + encodeURIComponent(tag) : '');
      dropsStatus = 'loading';
      if (!state.drops.length) renderDrops();

      try {
        const data = await apiFetch(endpoint);
        state.drops = extractList(data).map(normalizeDrop).filter(Boolean);
        dropsStatus = 'ready';
        clearAllTimers();
        renderDrops();
      } catch (error) {
        dropsStatus = state.drops.length ? 'ready' : 'error';
        renderDrops();
      }
    }

    /* ---------- Действия с дропами ---------- */
    async function reserveDrop(dropId, button) {
      await runLocked(button, async () => {
        const data = await apiFetch('/api/v1/drops/' + encodeURIComponent(dropId) + '/reserve', 'POST', { ttl_seconds: 120 });
        const payload = unwrap(data);
        const ttl = asNumber(payload && payload.ttl_seconds, 120) || 120;
        const parsedExpires = toTimestamp(payload ? payload.expires_at : null);
        const expiresAt = Number.isFinite(parsedExpires) ? parsedExpires : Date.now() + Math.max(1, ttl) * 1000;
        const promoCode = pickPromoCode(data);

        clearReservation(dropId);
        state.reservations[dropId] = {
          promoCode: promoCode,
          expiresAt: expiresAt,
          ttlSeconds: ttl,
          intervalId: null
        };

        updateCard(dropId);
        if (state.activeTab === 'showcase') startTimer(dropId);
        showToast('Дроп забронирован на 2 минуты', 'success');
      });
    }

    async function confirmReservation(dropId, button) {
      await runLocked(button, async () => {
        const data = await apiFetch('/api/v1/drops/' + encodeURIComponent(dropId) + '/confirm', 'POST');
        const promoCode = pickPromoCode(data);

        clearReservation(dropId);
        if (promoCode) state.lastCodes[dropId] = promoCode;
        updateCard(dropId);

        showToast(promoCode ? 'Бронь подтверждена. Промокод получен' : 'Бронь подтверждена', 'success');
        await loadDrops();
      });
    }

    async function claimDrop(dropId, button) {
      await runLocked(button, async () => {
        const data = await apiFetch('/api/v1/drops/' + encodeURIComponent(dropId) + '/claim', 'POST');
        const promoCode = pickPromoCode(data);

        clearReservation(dropId);
        if (promoCode) {
          state.lastCodes[dropId] = promoCode;
          showToast('Промокод получен', 'success');
        } else {
          showToast('Запрос выполнен', 'success');
        }

        updateCard(dropId);
        await loadDrops();
      });
    }

    /* ---------- Мои промокоды ---------- */
    function normalizeClaim(raw) {
      if (!raw || typeof raw !== 'object') return null;
      const rawId = raw.drop_id !== undefined ? raw.drop_id : raw.dropId;
      return {
        dropId: rawId === undefined || rawId === null ? '' : String(rawId),
        promoCode: pickPromoCode(raw),
        claimedAt: raw.claimed_at !== undefined ? raw.claimed_at : (raw.claimedAt !== undefined ? raw.claimedAt : null)
      };
    }

    function createClaimItem(claim) {
      const item = el('div', 'claim');
      const info = el('div', 'claim__info');
      info.appendChild(el('span', 'claim__title', claim.dropId ? 'Дроп #' + claim.dropId : 'Дроп'));
      info.appendChild(el('span', 'claim__meta', 'Получен: ' + formatDate(claim.claimedAt)));

      const right = el('div', 'claim__right');
      if (claim.promoCode) {
        right.appendChild(el('code', 'claim__code', claim.promoCode));
        right.appendChild(makeButton('Копировать', 'btn btn--sm', { action: 'copy', code: claim.promoCode }));
      } else {
        right.appendChild(el('span', 'claim__meta', 'Код недоступен'));
      }

      item.appendChild(info);
      item.appendChild(right);
      return item;
    }

    function renderMyTab() {
      if (!dom.myContent) return;
      dom.myContent.replaceChildren();

      if (!state.user) {
        myStatus = 'guest';
        const box = el('div', 'surface guest');
        box.appendChild(el('h3', 'section-title', 'Войдите в аккаунт'));
        box.appendChild(el('p', 'panel-subtitle', 'Чтобы видеть свои промокоды и статистику, войдите или зарегистрируйтесь.'));

        const actions = el('div', 'guest__actions');
        actions.appendChild(makeButton('Войти', 'btn btn--primary', { action: 'open-auth', mode: 'login' }));
        actions.appendChild(makeButton('Регистрация', 'btn', { action: 'open-auth', mode: 'register' }));
        box.appendChild(actions);
        dom.myContent.appendChild(box);
        return;
      }

      if (myStatus === 'loading' && !state.myStats && !state.myClaims.length) {
        dom.myContent.appendChild(el('p', 'empty-message', 'Загружаем ваши промокоды…'));
        return;
      }

      const stats = state.myStats || {};
      const totalClaims = asNumber(stats.total_claims !== undefined ? stats.total_claims : stats.totalClaims, 0);
      const favoriteTags = normalizeTags(stats.favorite_tags !== undefined ? stats.favorite_tags : stats.favoriteTags);

      const statsGrid = el('div', 'stats-grid');

      const totalCard = el('div', 'stat');
      totalCard.appendChild(el('span', 'stat__label', 'Всего получено'));
      totalCard.appendChild(el('span', 'stat__value', String(totalClaims)));
      statsGrid.appendChild(totalCard);

      const tagsCard = el('div', 'stat');
      tagsCard.appendChild(el('span', 'stat__label', 'Любимые теги'));
      if (favoriteTags.length) {
        const tags = el('div', 'tags');
        favoriteTags.forEach(tag => tags.appendChild(el('span', 'tag', tag)));
        tagsCard.appendChild(tags);
      } else {
        tagsCard.appendChild(el('span', 'stat__value stat__value--muted', '—'));
      }
      statsGrid.appendChild(tagsCard);

      dom.myContent.appendChild(statsGrid);
      dom.myContent.appendChild(el('h3', 'section-title', 'Полученные промокоды'));

      if (!state.myClaims.length) {
        dom.myContent.appendChild(el('p', 'empty-message', 'Пока нет полученных промокодов.'));
        return;
      }

      const list = el('div', 'claims');
      const fragment = document.createDocumentFragment();
      state.myClaims.forEach(claim => fragment.appendChild(createClaimItem(claim)));
      list.appendChild(fragment);
      dom.myContent.appendChild(list);
    }

    async function loadMyData() {
      if (!state.user) {
        myStatus = 'guest';
        state.myStats = null;
        state.myClaims = [];
        renderMyTab();
        return;
      }

      myStatus = 'loading';
      renderMyTab();

      const results = await Promise.allSettled([
        apiFetch(ENDPOINTS.meStats),
        apiFetch(ENDPOINTS.meClaims)
      ]);

      const statsResult = results[0];
      const claimsResult = results[1];

      if (statsResult.status === 'fulfilled') {
        const payload = unwrap(statsResult.value);
        state.myStats = payload && typeof payload === 'object' ? payload : null;
      }
      if (claimsResult.status === 'fulfilled') {
        state.myClaims = extractList(claimsResult.value).map(normalizeClaim).filter(Boolean);
      }

      myStatus = 'ready';
      renderMyTab();
    }

    /* ---------- Админка: аналитика ---------- */
    function normalizeAnalyticsRow(raw) {
      if (!raw || typeof raw !== 'object') return null;
      const tag = asString(raw.tag !== undefined ? raw.tag : raw.name, '').trim();
      if (!tag) return null;
      return {
        tag: tag,
        claimsCount: asNumber(raw.claims_count !== undefined ? raw.claims_count : raw.claimsCount, 0),
        dropsCount: asNumber(raw.drops_count !== undefined ? raw.drops_count : raw.dropsCount, 0)
      };
    }

    function renderAdminTokenState() {
      if (!dom.adminTokenHint) return;
      const saved = hasAdminToken();
      dom.adminTokenHint.textContent = saved
        ? 'Токен сохранён: админ-запросы подписываются заголовком X-Admin-Token.'
        : 'Токен не задан — админ-запросы будут отклонены.';
      dom.adminTokenHint.classList.toggle('is-warning', !saved);
    }

    function renderAdminAnalytics() {
      if (!dom.analyticsBody) return;
      dom.analyticsBody.replaceChildren();

      if (!state.adminAnalytics.length) {
        const row = document.createElement('tr');
        const cell = el(
          'td',
          'table__empty',
          hasAdminToken() ? 'Нет данных. Нажмите «Обновить аналитику».' : 'Сначала сохраните токен администратора.'
        );
        cell.colSpan = 3;
        row.appendChild(cell);
        dom.analyticsBody.appendChild(row);
        return;
      }

      const fragment = document.createDocumentFragment();
      state.adminAnalytics.forEach(item => {
        const row = document.createElement('tr');
        row.appendChild(el('td', '', item.tag));
        row.appendChild(el('td', 'is-numeric', String(item.claimsCount)));
        row.appendChild(el('td', 'is-numeric', String(item.dropsCount)));
        fragment.appendChild(row);
      });
      dom.analyticsBody.appendChild(fragment);
    }

    async function loadAnalytics(options = {}) {
      if (!hasAdminToken()) {
        state.adminAnalytics = [];
        renderAdminAnalytics();
        if (!options.silent) showToast('Сначала сохраните токен администратора', 'error');
        return;
      }

      try {
        const data = await apiFetch(ENDPOINTS.analyticsTags, 'GET', null, true);
        state.adminAnalytics = extractList(data).map(normalizeAnalyticsRow).filter(Boolean);
        renderAdminAnalytics();
        if (!options.silent) showToast('Аналитика обновлена', 'success');
      } catch (error) {
        /* apiFetch уже показал сообщение об ошибке */
      }
    }

    /* ---------- Общий рендер ---------- */
    function renderHeader() {
      if (!dom.userBox) return;
      dom.userBox.replaceChildren();

      if (state.user) {
        const email = el('span', 'user-email', state.user.email);
        email.title = state.user.email;
        dom.userBox.appendChild(email);
        dom.userBox.appendChild(makeButton('Выйти', 'btn btn--ghost', { action: 'logout' }));
        return;
      }

      dom.userBox.appendChild(makeButton('Войти', 'btn', { action: 'open-auth', mode: 'login' }));
      dom.userBox.appendChild(makeButton('Регистрация', 'btn btn--primary', { action: 'open-auth', mode: 'register' }));
    }

    function renderTabs() {
      if (!dom.tabButtons) return;
      dom.tabButtons.forEach(button => {
        const isActive = button.dataset.tab === state.activeTab;
        button.classList.toggle('is-active', isActive);
        button.setAttribute('aria-selected', isActive ? 'true' : 'false');
      });
    }

    function renderPanels() {
      Object.keys(dom.panels).forEach(key => {
        const panel = dom.panels[key];
        if (panel) panel.hidden = key !== state.activeTab;
      });
    }

    function renderSearchState() {
      if (dom.resetFilterBtn) dom.resetFilterBtn.hidden = state.tagFilter === '';
      if (dom.tagInput && dom.tagInput.value !== state.tagFilter) dom.tagInput.value = state.tagFilter;
    }

    function render() {
      renderHeader();
      renderTabs();
      renderPanels();
      renderSearchState();
      renderDrops();
      renderMyTab();
      renderAdminAnalytics();
      renderAdminTokenState();
    }

    /* ---------- Модальное окно авторизации ---------- */
    function renderAuthModalMode() {
      const isRegister = state.authModal.mode === 'register';

      if (dom.authTitle) dom.authTitle.textContent = isRegister ? 'Регистрация' : 'Вход';
      if (dom.authHint) {
        dom.authHint.textContent = isRegister
          ? 'Создайте аккаунт, чтобы бронировать дропы и получать промокоды.'
          : 'Войдите, чтобы бронировать дропы и получать промокоды.';
      }
      if (dom.authButtons) {
        dom.authButtons.forEach(button => {
          const active = button.dataset.authMode === state.authModal.mode;
          button.classList.toggle('btn--primary', active);
          button.setAttribute('aria-pressed', active ? 'true' : 'false');
        });
      }
      if (dom.authPassword) {
        dom.authPassword.autocomplete = isRegister ? 'new-password' : 'current-password';
      }
    }

    function openAuthModal(mode) {
      state.authModal = { open: true, mode: mode === 'register' ? 'register' : 'login' };
      if (!dom.authModal) return;
      dom.authModal.hidden = false;
      document.body.classList.add('modal-open');
      renderAuthModalMode();
      window.setTimeout(() => {
        if (dom.authEmail) dom.authEmail.focus();
      }, 0);
    }

    function closeAuthModal() {
      state.authModal.open = false;
      if (!dom.authModal) return;
      dom.authModal.hidden = true;
      document.body.classList.remove('modal-open');
      if (dom.authPassword) dom.authPassword.value = '';
    }

    async function handleAuthSubmit(event) {
      event.preventDefault();
      const form = event.currentTarget;
      if (typeof form.reportValidity === 'function' && !form.reportValidity()) return;

      const mode = event.submitter && event.submitter.dataset.authMode
        ? event.submitter.dataset.authMode
        : state.authModal.mode;
      const email = dom.authEmail ? dom.authEmail.value.trim() : '';
      const password = dom.authPassword ? dom.authPassword.value : '';

      if (!email || !password) {
        showToast('Заполните email и пароль', 'error');
        return;
      }

      const buttons = dom.authButtons || [];
      buttons.forEach(button => {
        button.disabled = true;
      });

      try {
        const endpoint = mode === 'register' ? ENDPOINTS.register : ENDPOINTS.login;
        const data = await apiFetch(endpoint, 'POST', { email: email, password: password });
        const token = extractToken(data);
        if (!token) {
          showToast('Сервер не вернул токен', 'error');
          return;
        }

        const userEmail = extractEmail(data) || email;
        localStorage.setItem('token', token);
        localStorage.setItem('email', userEmail);
        localStorage.setItem('user', JSON.stringify({ email: userEmail }));
        state.user = { email: userEmail };

        form.reset();
        closeAuthModal();
        showToast('Успешный вход', 'success');
        render();

        if (state.activeTab === 'my') loadMyData();
      } catch (error) {
        /* apiFetch уже показал сообщение об ошибке */
      } finally {
        buttons.forEach(button => {
          button.disabled = false;
        });
      }
    }

    function handleModalClick(event) {
      if (event.target === dom.authModal) closeAuthModal();
    }

    function handleKeydown(event) {
      if (event.key === 'Escape' && state.authModal.open) {
        event.preventDefault();
        closeAuthModal();
      }
    }

    /* ---------- Буфер обмена ---------- */
    function fallbackCopy(text) {
      const textarea = document.createElement('textarea');
      textarea.value = text;
      textarea.setAttribute('readonly', '');
      textarea.style.position = 'fixed';
      textarea.style.top = '-1000px';
      textarea.style.left = '-1000px';
      textarea.style.opacity = '0';
      document.body.appendChild(textarea);

      const previousFocus = document.activeElement;
      const selection = document.getSelection();
      const previousRange = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null;

      textarea.select();
      textarea.setSelectionRange(0, textarea.value.length);

      let copied = false;
      try {
        copied = document.execCommand('copy');
      } finally {
        document.body.removeChild(textarea);
        if (selection && previousRange) {
          selection.removeAllRanges();
          selection.addRange(previousRange);
        }
        if (previousFocus && typeof previousFocus.focus === 'function') previousFocus.focus();
      }

      if (!copied) throw new Error('Копирование недоступно');
    }

    async function writeClipboard(text) {
      if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
        try {
          await navigator.clipboard.writeText(text);
          return;
        } catch (error) {
          /* переходим к fallback через временный textarea */
        }
      }
      fallbackCopy(text);
    }

    async function copyToClipboard(text) {
      const value = asString(text, '').trim();
      if (!value) {
        showToast('Нечего копировать', 'error');
        return;
      }
      try {
        await writeClipboard(value);
        showToast('Промокод скопирован', 'success');
      } catch (error) {
        showToast('Не удалось скопировать промокод', 'error');
      }
    }

    /* ---------- Навигация и сессия ---------- */
    function switchTab(tab) {
      if (!Object.prototype.hasOwnProperty.call(dom.panels, tab)) return;
      if (state.activeTab === tab) return;

      clearAllTimers();
      state.activeTab = tab;
      render();

      if (tab === 'showcase') {
        loadDrops();
      } else if (tab === 'my') {
        loadMyData();
      } else if (tab === 'admin') {
        if (hasAdminToken()) loadAnalytics({ silent: true });
      }
    }

    function logout() {
      localStorage.removeItem('token');
      localStorage.removeItem('email');
      localStorage.removeItem('user');
      clearAllTimers();

      state.user = null;
      state.reservations = {};
      state.lastCodes = {};
      state.myStats = null;
      state.myClaims = [];
      state.activeTab = 'showcase';
      myStatus = 'idle';

      render();
      showToast('Вы вышли из аккаунта', 'success');
      loadDrops();
    }

    function saveAdminToken() {
      if (!dom.adminTokenInput) return;
      const token = dom.adminTokenInput.value.trim();

      if (token) {
        localStorage.setItem('adminToken', token);
        showToast('Токен администратора сохранён', 'success');
      } else {
        localStorage.removeItem('adminToken');
        showToast('Токен администратора удалён', 'success');
      }

      renderAdminTokenState();
      renderAdminAnalytics();
      if (token) loadAnalytics({ silent: true });
    }

    /* ---------- Админка: формы ---------- */
    function parseTags(value) {
      return String(value)
        .split(',')
        .map(tag => tag.trim())
        .filter(Boolean);
    }

    function toIsoString(value) {
      if (!value) return '';
      const date = new Date(value);
      if (Number.isNaN(date.getTime())) return '';
      return date.toISOString();
    }

    async function handleCreateDrop(event) {
      event.preventDefault();
      const form = event.currentTarget;
      const submitButton = form.querySelector('button[type="submit"]');

      const title = byId('dropTitle') ? byId('dropTitle').value.trim() : '';
      if (!title) {
        showToast('Укажите название акции', 'error');
        return;
      }

      const body = { title: title };

      const description = byId('dropDescription') ? byId('dropDescription').value.trim() : '';
      if (description) body.description = description;

      const codePrefix = byId('dropCodePrefix') ? byId('dropCodePrefix').value.trim() : '';
      if (codePrefix) body.code_prefix = codePrefix;

      const totalRaw = byId('dropTotalCount') ? byId('dropTotalCount').value.trim() : '';
      if (totalRaw !== '') {
        const totalCount = Number(totalRaw);
        if (!Number.isFinite(totalCount) || totalCount < 0) {
          showToast('Количество кодов должно быть неотрицательным числом', 'error');
          return;
        }
        body.total_count = Math.trunc(totalCount);
      }

      const tags = byId('dropTags') ? parseTags(byId('dropTags').value) : [];
      if (tags.length) body.tags = tags;

      const startsAt = byId('dropStartsAt') ? toIsoString(byId('dropStartsAt').value) : '';
      if (startsAt) body.starts_at = startsAt;

      const endsAt = byId('dropEndsAt') ? toIsoString(byId('dropEndsAt').value) : '';
      if (endsAt) body.ends_at = endsAt;

      await runLocked(submitButton, async () => {
        await apiFetch(ENDPOINTS.drops, 'POST', body, true);
        form.reset();
        showToast('Акция создана', 'success');
        await loadDrops();
        await loadAnalytics({ silent: true });
      });
    }

    async function handleUploadCodes(event) {
      event.preventDefault();
      const form = event.currentTarget;
      const submitButton = form.querySelector('button[type="submit"]');

      const dropId = byId('codesDropId') ? byId('codesDropId').value.trim() : '';
      if (!dropId) {
        showToast('Укажите ID акции', 'error');
        return;
      }

      const codesText = byId('codesText') ? byId('codesText').value : '';
      const codes = codesText
        .split(/\r?\n/)
        .map(code => code.trim())
        .filter(Boolean);

      if (!codes.length) {
        showToast('Добавьте хотя бы один код', 'error');
        return;
      }

      await runLocked(submitButton, async () => {
        await apiFetch('/api/v1/drops/' + encodeURIComponent(dropId) + '/codes', 'POST', { codes: codes }, true);
        if (byId('codesText')) byId('codesText').value = '';
        showToast('Загружено кодов: ' + codes.length, 'success');
        await loadDrops();
        await loadAnalytics({ silent: true });
      });
    }

    /* ---------- Обработчики ---------- */
    function handleSearchSubmit(event) {
      event.preventDefault();
      const value = dom.tagInput ? dom.tagInput.value.trim() : '';
      state.tagFilter = value;
      renderSearchState();
      loadDrops();
    }

    function resetTagFilter() {
      state.tagFilter = '';
      renderSearchState();
      loadDrops();
    }

    function handleDocumentClick(event) {
      const target = event.target instanceof Element ? event.target.closest('[data-action]') : null;
      if (!target) return;

      const action = target.dataset.action;
      const dropId = target.dataset.dropId;

      switch (action) {
        case 'tab':
          switchTab(target.dataset.tab || 'showcase');
          break;
        case 'open-auth':
          openAuthModal(target.dataset.mode === 'register' ? 'register' : 'login');
          break;
        case 'close-modal':
          closeAuthModal();
          break;
        case 'logout':
          logout();
          break;
        case 'reset-filter':
          resetTagFilter();
          break;
        case 'reserve':
          if (dropId) reserveDrop(dropId, target);
          break;
        case 'claim':
          if (dropId) claimDrop(dropId, target);
          break;
        case 'confirm':
          if (dropId) confirmReservation(dropId, target);
          break;
        case 'copy':
          copyToClipboard(target.dataset.code || '');
          break;
        case 'save-admin-token':
          saveAdminToken();
          break;
        case 'refresh-analytics':
          runLocked(target, () => loadAnalytics());
          break;
        default:
          break;
      }
    }

    function cacheDom() {
      dom.userBox = byId('userBox');
      dom.panels = {
        showcase: byId('panel-showcase'),
        my: byId('panel-my'),
        admin: byId('panel-admin')
      };
      dom.tabButtons = Array.from(document.querySelectorAll('[data-tab]'));
      dom.searchForm = byId('searchForm');
      dom.tagInput = byId('tagInput');
      dom.resetFilterBtn = byId('resetFilterBtn');
      dom.dropsGrid = byId('dropsGrid');
      dom.dropsEmpty = byId('dropsEmpty');
      dom.myContent = byId('myContent');
      dom.analyticsBody = byId('analyticsBody');
      dom.adminTokenInput = byId('adminTokenInput');
      dom.adminTokenHint = byId('adminTokenHint');
      dom.authModal = byId('authModal');
      dom.authForm = byId('authForm');
      dom.authTitle = byId('authTitle');
      dom.authHint = byId('authHint');
      dom.authEmail = byId('authEmail');
      dom.authPassword = byId('authPassword');
      dom.authButtons = Array.from(document.querySelectorAll('[data-auth-mode]'));
      dom.toastContainer = byId('toastContainer');
      dom.createDropForm = byId('createDropForm');
      dom.codesForm = byId('codesForm');
    }

    function bindEvents() {
      document.addEventListener('click', handleDocumentClick);
      document.addEventListener('keydown', handleKeydown);
      on(dom.searchForm, 'submit', handleSearchSubmit);
      on(dom.authForm, 'submit', handleAuthSubmit);
      on(dom.authModal, 'click', handleModalClick);
      on(dom.createDropForm, 'submit', handleCreateDrop);
      on(dom.codesForm, 'submit', handleUploadCodes);
    }

    function restoreSession() {
      const token = localStorage.getItem('token');
      const email = readStoredEmail();
      state.user = token && email ? { email: email } : null;
    }

    function init() {
      cacheDom();
      restoreSession();
      bindEvents();

      if (dom.adminTokenInput) dom.adminTokenInput.value = localStorage.getItem('adminToken') || '';
      renderAdminTokenState();
      render();
      loadDrops();
    }

    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', init);
    } else {
      init();
    }

    const logoBtn = document.getElementById('logo-btn');
    if (logoBtn) {
      logoBtn.addEventListener('click', () => {
        state.activeTab = 'showcase';
        render();
        if (typeof fetchDrops === 'function') {
          fetchDrops();
        }
      });
    }
