// Downloads over several connections, for the panel and the public share page. Loaded before them.
'use strict';

// Bytes per second over the last few seconds. marks: [time, bytes], oldest first.
function speedOf(marks, n) {
  const now = Date.now();
  marks.push([now, n]);
  while (marks.length > 2 && now - marks[0][0] > 6000) marks.shift();
  const [t0, n0] = marks[0];
  return now > t0 ? Math.max(0, n - n0) / (now - t0) * 1000 : 0;
}
function timeLeft(rest, speed) {
  if (!(speed > 0) || rest <= 0) return '';
  const s = Math.ceil(rest / speed);
  if (s < 60) return ` · 剩 ${s} 秒`;
  const m = Math.ceil(s / 60);
  if (m < 60) return ` · 剩 ${m} 分钟`;
  return m < 2880 ? ` · 剩 ${Math.floor(m / 60)} 小时${m % 60 ? ` ${m % 60} 分` : ''}` : ` · 剩 ${Math.round(m / 1440)} 天`;
}

// Answers from a proxy on the way or a panel that is just restarting; the request may work next time.
const flakyStatus = (c) => c === 408 || c === 429 || (c >= 502 && c <= 504) || (c >= 520 && c <= 530);
const RETRY_WAITS = [1, 2, 4, 8, 15, 30, 30];
// Waits before the next attempt, or less when the network comes back or stopped() turns true.
async function retryPause(n, stopped) {
  const until = Date.now() + RETRY_WAITS[n] * 1000;
  let back = false;
  const on = () => { back = true; };
  window.addEventListener('online', on);
  while (Date.now() < until && !back && !stopped()) await new Promise(r => setTimeout(r, 250));
  window.removeEventListener('online', on);
}

// Large files are fetched over several connections and written straight to disk, and a broken
// connection continues where it stopped. That needs a file picker with write access (Chrome and
// Edge on a computer, over HTTPS); everything else is left to the browser, which can resume too.
const DL_MIN = 32 * 1024 * 1024, DL_LANES = 4;
const canParts = (size) => !!window.showSaveFilePicker && size >= DL_MIN;
const newParts = (name, size) => ({ name, size, got: 0, marks: [], retrying: 0, cancelled: false, saving: false, ctl: new AbortController() });
// Downloads url into the picked file. dl comes from newParts and shows the progress; to cancel, set
// dl.cancelled and abort dl.ctl. Throws when the file could not be completed.
async function fetchParts(url, handle, dl, onLogin) {
  let out = null, tag = null, next = 0, failed = null;
  const dead = () => dl.cancelled || !!failed;
  const sameFile = (t) => { t = (t || '').replace(/^W\//, ''); if (tag === null) tag = t; else if (t !== tag) throw new Error('文件在下载期间被修改了，请重新下载'); };
  const check = async (r, want) => {
    if (r.status === want) return;
    if (r.status === 401 && onLogin) onLogin();
    const d = await r.json().catch(() => null);
    throw Object.assign(new Error((d && d.error) || (r.ok ? '服务器不支持分段下载' : `下载失败（${r.status}）`)), { retry: flakyStatus(r.status) });
  };
  // Runs one step until it works. Any progress resets the number of attempts.
  const persist = async (step, progress = () => 0) => {
    for (let n = 0, last = progress(); ; n++) {
      try { return await step(); }
      catch (e) {
        if (dead()) throw e;
        const at = progress();
        if (at > last) { n = 0; last = at; }
        // fetch reports a lost connection as a TypeError
        if (!(e.retry || e instanceof TypeError) || n >= RETRY_WAITS.length) throw e;
        dl.retrying++;
        await retryPause(n, dead);
        dl.retrying--;
        if (dead()) throw e;
      }
    }
  };
  const opt = (h) => ({ headers: h, credentials: 'same-origin', cache: 'no-store', signal: dl.ctl.signal });
  try {
    out = await handle.createWritable();
    dl.size = await persist(async () => { // one byte, to learn the size; proxies may drop it from HEAD
      const r = await fetch(url, opt({ Range: 'bytes=0-0' }));
      if (r.status === 200) { r.body?.cancel(); throw new Error('服务器不支持分段下载'); }
      await check(r, 206);
      sameFile(r.headers.get('ETag'));
      await r.arrayBuffer();
      const n = +(r.headers.get('Content-Range') || '').split('/')[1];
      if (!n) throw new Error('服务器不支持分段下载');
      return n;
    });
    const piece = Math.min(64 * 1024 * 1024, Math.max(8 * 1024 * 1024, Math.ceil(dl.size / DL_LANES)));
    const lane = async () => {
      while (next < dl.size && !dead()) {
        let pos = next;
        const end = next = Math.min(dl.size, next + piece);
        await persist(async () => {
          // a line that is up but silent would otherwise hang forever
          const ctl = new AbortController(), stop = () => ctl.abort();
          dl.ctl.signal.addEventListener('abort', stop);
          let stalled = false, seen = Date.now();
          const guard = setInterval(() => { if (Date.now() - seen > 60000) { stalled = true; stop(); } }, 5000);
          try {
            const r = await fetch(url, { ...opt({ Range: `bytes=${pos}-${end - 1}` }), signal: ctl.signal });
            await check(r, 206);
            sameFile(r.headers.get('ETag'));
            if (!(r.headers.get('Content-Range') || '').startsWith(`bytes ${pos}-${end - 1}/`)) throw new Error('服务器返回了错误的分段');
            const rd = r.body.getReader();
            while (pos < end) {
              const { done, value } = await rd.read();
              if (done) throw Object.assign(new Error('连接中断'), { retry: true });
              seen = Date.now();
              try { await out.write({ type: 'write', position: pos, data: value }); }
              catch (e) { throw new Error(e.name === 'QuotaExceededError' ? '磁盘空间不足' : '写入文件失败：' + e.message); }
              pos += value.length; dl.got += value.length;
              seen = Date.now();
            }
          } catch (e) {
            if (stalled) throw Object.assign(new Error('连接长时间没有数据'), { retry: true });
            throw e;
          } finally { clearInterval(guard); dl.ctl.signal.removeEventListener('abort', stop); }
        }, () => pos);
      }
    };
    await Promise.all(Array.from({ length: DL_LANES }, () => lane().catch(e => { failed ||= e; dl.ctl.abort(); })));
    if (failed) throw failed;
    if (dl.cancelled) throw new Error('已取消');
    if (dl.got !== dl.size) throw new Error('文件没有下载完整');
    dl.saving = true;
    await out.close(); // only now does the file appear under its name
    out = null;
  } catch (e) {
    if (out) await out.abort().catch(() => {});
    throw e;
  }
}
