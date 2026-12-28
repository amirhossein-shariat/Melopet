// Sign in, sign up and password reset for partner clinics, on the same API the app uses.
// Nothing is stored in the browser: the session ends when the page is closed.
(() => {
  const $ = id => document.getElementById(id);
  const forms = ['login', 'code', 'verify', 'signup', 'newpass'];
  let mode = 'login', mobile = '', proof = '';

  const digits = s => s.trim().replace(/[۰-۹]/g, d => '۰۱۲۳۴۵۶۷۸۹'.indexOf(d));
  const say = text => { $('msg').textContent = text; };
  const show = id => {
    forms.forEach(f => { $(f).hidden = f !== id; });
    $('done').hidden = id !== 'done';
    $('tabs').hidden = id === 'done';
    say('');
  };
  const tab = name => {
    mode = name === 'signup' || name === 'reset' ? name : 'login';
    proof = '';
    forms.forEach(f => $(f).reset());
    document.querySelectorAll('[data-tab]').forEach(b => b.setAttribute('aria-selected', b.dataset.tab === mode));
    show(mode === 'login' ? 'login' : 'code');
  };

  async function api(path, body) {
    let res, data;
    try {
      res = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      data = await res.json();
    } catch { throw new Error('ارتباط با سرور برقرار نشد؛ دوباره تلاش کنید'); }
    if (!res.ok) {
      // the server's own messages are Persian; PocketBase's generic ones are not
      const persian = /[\u0600-\u06FF]/.test(data.message || '');
      throw new Error(persian ? data.message : 'اطلاعات وارد شده پذیرفته نشد؛ بررسی کنید و دوباره تلاش کنید');
    }
    return data;
  }

  const welcome = user => {
    show('done');
    $('hello').textContent = 'خوش آمدید' + (user.clinic_name ? '، ' + user.clinic_name : '');
    $('status').textContent = user.approved ? 'حساب شما تأیید شده است.' : 'حساب شما در انتظار تأیید آزمایشگاه است.';
  };
  const signIn = async (identity, password) => {
    const data = await api('/api/collections/users/auth-with-password', { identity, password });
    welcome(data.record);
  };

  const submit = {
    async login(v) { await signIn(digits(v.mobile), v.password); },
    async code(v) {
      mobile = digits(v.mobile);
      await api('/api/melopet/auth/request-code', { mobile, purpose: mode });
      show('verify');
      say('کد تأیید پیامک شد.');
    },
    async verify(v) {
      proof = (await api('/api/melopet/auth/verify', { mobile, code: digits(v.code), purpose: mode })).proof;
      show(mode === 'signup' ? 'signup' : 'newpass');
    },
    async signup(v) {
      if (v.password !== v.passwordConfirm) throw new Error('تکرار رمز با رمز یکسان نیست');
      await api('/api/collections/users/records', {
        ...v, phone: digits(v.phone), mobile, otp_proof: proof,
        name: v.doctor_name, emailVisibility: false,
      });
      await signIn(mobile, v.password);
    },
    async newpass(v) {
      if (v.password !== v.passwordConfirm) throw new Error('تکرار رمز با رمز یکسان نیست');
      welcome((await api('/api/melopet/auth/reset-password', { mobile, proof, ...v })).record);
    },
  };

  forms.forEach(id => $(id).addEventListener('submit', async e => {
    e.preventDefault();
    const button = e.target.querySelector('button');
    const values = Object.fromEntries(new FormData(e.target));
    button.disabled = true;
    say('لطفاً صبر کنید…');
    try {
      say('');
      await submit[id](values);
    } catch (err) {
      say(err.message);
    } finally {
      button.disabled = false;
    }
  }));
  document.querySelectorAll('[data-tab]').forEach(b => b.addEventListener('click', () => tab(b.dataset.tab)));
  $('logout').addEventListener('click', () => tab('login'));
  window.addEventListener('hashchange', () => tab(location.hash.slice(1)));
  tab(location.hash.slice(1));
})();
