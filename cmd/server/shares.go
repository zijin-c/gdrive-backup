package main

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gbackup/internal/proto"
)

func (st *Store) Share(id string) *Share {
	for _, sh := range st.S.Shares {
		if sh.ID == id {
			return sh
		}
	}
	return nil
}

type shareView struct {
	*Share
	URL     string `json:"url"`
	Expired bool   `json:"expired"`
}

func shareExpired(sh *Share) bool {
	return !sh.ExpiresAt.IsZero() && time.Now().After(sh.ExpiresAt)
}

func shareURL(base string, sh *Share) string {
	u := base + "/s/" + sh.ID
	if sh.Code != "" {
		u += "?code=" + url.QueryEscape(sh.Code)
	}
	return u
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	base := s.publicURL(r)
	s.st.mu.Lock()
	out := make([]shareView, 0, len(s.st.S.Shares))
	for i := len(s.st.S.Shares) - 1; i >= 0; i-- {
		sh := s.st.S.Shares[i]
		out = append(out, shareView{Share: sh, URL: shareURL(base, sh), Expired: shareExpired(sh)})
	}
	s.st.mu.Unlock()
	writeJSON(w, 200, out)
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path        string `json:"path"`
		Size        int64  `json:"size"`
		ExpireHours int    `json:"expire_hours"` // 0 = never
		Code        string `json:"code"`         // optional access code
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p, err := cleanDrivePath(req.Path)
	if err != nil || p == "" {
		writeErr(w, 400, "非法文件路径")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	// Resolve file size if not provided
	size := req.Size
	if size <= 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		if st, err := statDriveFile(ctx, dc, p); err == nil {
			size = max(st.Size, 0)
		}
		cancel()
	}
	name := path.Base(p)
	code := strings.TrimSpace(req.Code)
	if len(code) > 32 {
		code = code[:32]
	}
	sh := &Share{
		ID:        newID(8),
		Path:      p,
		Name:      name,
		Size:      size,
		Encrypted: strings.HasSuffix(name, ".enc"),
		Code:      code,
		CreatedAt: time.Now(),
	}
	if req.ExpireHours > 0 {
		sh.ExpiresAt = time.Now().Add(time.Duration(req.ExpireHours) * time.Hour)
	}
	s.st.mu.Lock()
	s.st.S.Shares = append(s.st.S.Shares, sh)
	err = s.st.Save()
	if err != nil {
		s.st.S.Shares = s.st.S.Shares[:len(s.st.S.Shares)-1]
	}
	s.st.mu.Unlock()
	if err != nil { // it would be gone after the next restart
		writeErr(w, 500, "分享没有创建，数据无法保存到磁盘："+err.Error())
		return
	}
	writeJSON(w, 200, shareView{Share: sh, URL: shareURL(s.publicURL(r), sh), Expired: false})
}

func (s *Server) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	kept := s.st.S.Shares[:0]
	for _, sh := range s.st.S.Shares {
		if sh.ID != id {
			kept = append(kept, sh)
		}
	}
	s.st.S.Shares = kept
	s.st.Save()
	s.st.mu.Unlock()
	log.Printf("分享 %q 已从 %s 取消", id, clientIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- Public share endpoints ----------

var shareToken = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

func (s *Server) handleShareInfo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	sh := s.st.Share(id)
	if sh == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "分享链接不存在或已被取消")
		return
	}
	resp := map[string]any{
		"id":         sh.ID,
		"name":       sh.Name,
		"size":       sh.Size,
		"encrypted":  sh.Encrypted,
		"need_code":  sh.Code != "",
		"expires_at": sh.ExpiresAt,
		"expired":    shareExpired(sh),
		"cached":     shareCacheable(sh, sh.Size),
		"downloads":  sh.Downloads,
		"created_at": sh.CreatedAt,
	}
	s.st.mu.Unlock()
	writeJSON(w, 200, resp)
}

func (s *Server) handleShareDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	s.st.mu.Lock()
	sh := s.st.Share(id)
	if sh == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "分享链接不存在或已被取消")
		return
	}
	if shareExpired(sh) {
		s.st.mu.Unlock()
		writeErr(w, 410, "分享链接已过期")
		return
	}
	if sh.Code != "" && subtle.ConstantTimeCompare([]byte(code), []byte(sh.Code)) != 1 {
		s.st.mu.Unlock()
		time.Sleep(400 * time.Millisecond)
		writeErr(w, 403, "提取码不正确")
		return
	}
	if r.URL.Query().Get("check") == "1" {
		s.st.mu.Unlock()
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	p, name := sh.Path, sh.Name
	if firstRequest(r) {
		sh.Downloads++
		s.st.Save()
	}
	s.st.mu.Unlock()

	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	if r.URL.Query().Get("inline") == "1" {
		if strings.HasSuffix(name, ".sha256") {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		} else if ct := imageContentType(name); ct != "" {
			setImageHeaders(w, ct)
			w.Header().Set("Cache-Control", "private, max-age=300")
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
		}
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
		// The page can't see its download begin, but this cookie arrives with the first bytes.
		setShareStarted(w, r, id)
		s.serveDriveFile(w, r, dc, p)
		return
	}
	s.streamFile(w, r, dc, p)
}

func setShareStarted(w http.ResponseWriter, r *http.Request, id string) {
	if t := r.URL.Query().Get("t"); shareToken.MatchString(t) {
		http.SetCookie(w, &http.Cookie{Name: "gb_dl_" + t, Value: "1", Path: "/s/" + id, MaxAge: 60, SameSite: http.SameSiteLaxMode})
	}
}

// Shared files without a code may be kept by Cloudflare close to the people who download them. They
// have an address of their own, so that a cache rule can't touch anything else. Browsers and other
// proxies ignore this header.
const (
	cdnCacheHeader = "Cloudflare-CDN-Cache-Control"
	cdnMaxSize     = 512 * 1000 * 1000 // what the free plan keeps
	cdnMaxAge      = time.Hour         // a cancelled share may live on for this long
)

func shareCacheable(sh *Share, size int64) bool {
	return sh.Code == "" && size > 0 && size <= cdnMaxSize
}

// openShare finds a share that needs no code, or answers the request itself.
func (s *Server) openShare(w http.ResponseWriter, r *http.Request) (Share, *proto.DriveConf, bool) {
	w.Header().Set("Cache-Control", "no-store")
	s.st.mu.Lock()
	var sh Share
	if p := s.st.Share(r.PathValue("id")); p != nil {
		sh = *p
	}
	s.st.mu.Unlock()
	switch {
	case sh.ID == "" || sh.Code != "":
		writeErr(w, 404, "分享链接不存在或已被取消")
		return sh, nil, false
	case shareExpired(&sh):
		writeErr(w, 410, "分享链接已过期")
		return sh, nil, false
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return sh, nil, false
	}
	return sh, dc, true
}

// handleShareStart counts the download, which the panel doesn't see once the file is cached, and sends
// the browser to the file. The address changes with the file, so that nobody gets an old version.
func (s *Server) handleShareStart(w http.ResponseWriter, r *http.Request) {
	sh, dc, ok := s.openShare(w, r)
	if !ok {
		return
	}
	st, err := statDriveFile(r.Context(), dc, sh.Path)
	if err != nil {
		writeErr(w, 502, truncTailUTF8(err.Error(), 400))
		return
	}
	if !shareCacheable(&sh, st.Size) {
		http.Redirect(w, r, "/s/"+sh.ID+"/download?"+r.URL.RawQuery, http.StatusFound)
		return
	}
	s.st.mu.Lock()
	if p := s.st.Share(sh.ID); p != nil {
		p.Downloads++
		s.st.Save()
	}
	s.st.mu.Unlock()
	setShareStarted(w, r, sh.ID)
	http.Redirect(w, r, "/s/"+sh.ID+"/file?v="+strings.Trim(st.etag(), "\""), http.StatusFound)
}

func (s *Server) handleShareFile(w http.ResponseWriter, r *http.Request) {
	sh, dc, ok := s.openShare(w, r)
	if !ok {
		return
	}
	age := cdnMaxAge
	if !sh.ExpiresAt.IsZero() {
		age = min(age, time.Until(sh.ExpiresAt))
	}
	// Only the current version, and never under an address that belongs to another one.
	if st, err := statDriveFile(r.Context(), dc, sh.Path); err == nil && shareCacheable(&sh, st.Size) &&
		r.URL.Query().Get("v") == strings.Trim(st.etag(), "\"") && age >= time.Minute {
		w.Header().Set(cdnCacheHeader, "public, max-age="+strconv.Itoa(int(age.Seconds())))
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(sh.Name))
	s.serveDriveFile(w, r, dc, sh.Path)
}

func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte(sharePageHTML))
}

const sharePageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>文件分享 · GBackup</title>
<style>
:root{--bg:#f5f5f7;--card:#fff;--fill:rgba(118,118,128,.12);--fill2:rgba(118,118,128,.08);--sep:rgba(60,60,67,.12);--label:#1d1d1f;--label2:#6e6e73;--label3:#86868b;--blue:#0071e3;--blue2:#0077ed;--red:#ff3b30;--orange:#ff9500;--sh:0 2px 6px rgba(0,0,0,.04),0 14px 40px rgba(0,0,0,.08);--font:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Microsoft YaHei",sans-serif;--mono:"SF Mono",ui-monospace,Menlo,Consolas,monospace}
@media(prefers-color-scheme:dark){:root{--bg:#000;--card:#1c1c1e;--fill:rgba(118,118,128,.24);--fill2:rgba(118,118,128,.16);--sep:rgba(84,84,88,.55);--label:#f5f5f7;--label2:#a1a1a6;--label3:#8e8e93;--blue:#0a84ff;--blue2:#409cff;--red:#ff453a;--orange:#ff9f0a;--sh:0 0 0 .5px rgba(255,255,255,.08),0 20px 60px rgba(0,0,0,.6)}}
*{box-sizing:border-box}html,body{margin:0;min-height:100vh}
body{background:radial-gradient(1000px 500px at 50% -10%,rgba(0,113,227,.08),transparent 70%),var(--bg);color:var(--label);font:14px/1.5 var(--font);display:grid;place-items:center;padding:24px;-webkit-font-smoothing:antialiased}
.card{width:100%;max-width:440px;background:var(--card);border-radius:24px;box-shadow:var(--sh);padding:32px 28px 28px;text-align:center}
.brand{display:inline-flex;align-items:center;gap:8px;color:var(--label3);font-size:13px;font-weight:600;margin-bottom:22px}
.ic{width:64px;height:76px;margin:0 auto 16px;display:grid;place-items:center}
h1{margin:0;font-size:18px;font-weight:700;word-break:break-all;line-height:1.4}
.meta{margin:8px 0 22px;color:var(--label2);font-size:13px;display:flex;justify-content:center;gap:10px;flex-wrap:wrap}
.pill{display:inline-flex;align-items:center;height:22px;padding:0 9px;border-radius:99px;font-size:12px;font-weight:600;background:var(--fill2);color:var(--label2)}
.pill.orange{background:rgba(255,149,0,.14);color:var(--orange)}
.inp{width:100%;height:44px;border:0;border-radius:12px;background:var(--fill2);color:var(--label);padding:0 14px;font-size:16px;font-family:var(--mono);text-align:center;letter-spacing:.12em;outline:none;margin-bottom:12px}
.inp:focus{box-shadow:0 0 0 1.5px var(--blue),0 0 0 4px rgba(0,113,227,.2)}
.btn{width:100%;height:44px;border:0;border-radius:99px;background:var(--blue);color:#fff;font-size:15px;font-weight:600;cursor:pointer;display:inline-flex;align-items:center;justify-content:center;gap:8px;text-decoration:none;transition:transform .2s,background .2s}
.btn:hover{background:var(--blue2)}.btn:active{transform:scale(.97)}.btn:disabled{opacity:.5;cursor:default}
.btn.busy:disabled{opacity:.7;cursor:progress}.spin{width:16px;height:16px;border-radius:50%;border:2px solid rgba(255,255,255,.4);border-top-color:#fff;animation:spin .8s linear infinite}@keyframes spin{to{transform:rotate(360deg)}}
.btn.sec{background:var(--fill);color:var(--label);margin-top:10px;height:38px;font-size:14px}
.err{color:var(--red);font-size:13px;margin:0 0 12px}
.note{text-align:left;background:var(--fill2);border-radius:12px;padding:10px 12px;font-size:12px;color:var(--label2);margin-top:14px;line-height:1.6}
.note code{font-family:var(--mono);word-break:break-all}
.pre{text-align:left;background:#1c1c1e;color:#e5e5ea;border-radius:12px;padding:12px;font:12px/1.6 var(--mono);overflow:auto;max-height:200px;margin-top:12px;white-space:pre-wrap;word-break:break-all}
</style>
</head>
<body>
<div class="card" id="box"><div style="color:var(--label3);padding:32px 0">正在加载分享信息…</div></div>
<script src="/dl.js"></script>
<script>
const id = location.pathname.split('/').pop();
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function bytes(n){if(!n||n<=0)return'未知大小';const u=['B','KB','MB','GB','TB'];let i=0;while(n>=1000&&i<u.length-1){n/=1024;i++}return(i===0||n>=100?n.toFixed(0):n.toFixed(1))+' '+u[i]}
function docSvg(name){
  const k=/\.sha256$/.test(name)?'SHA':/\.enc$/.test(name)?'ENC':/\.zst/.test(name)?'ZST':/\.gz/.test(name)?'GZ':/\.tar/.test(name)?'TAR':'FILE';
  const c={ZST:['#54b2ff','#0a6ee8'],GZ:['#44d4e6','#0c98b5'],TAR:['#8580ff','#524ce0'],ENC:['#ffbe55','#f58200'],SHA:['#b8bac2','#7e808a'],FILE:['#b8bac2','#7e808a']}[k];
  return '<svg width="58" height="70" viewBox="0 0 40 48"><defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="'+c[0]+'"/><stop offset="1" stop-color="'+c[1]+'"/></linearGradient></defs><path d="M7 1.5h18a3 3 0 0 1 2.12.88l9.5 9.5A3 3 0 0 1 37.5 14v27.5a5 5 0 0 1-5 5H7a5 5 0 0 1-5-5v-35a5 5 0 0 1 5-5Z" fill="url(#g)"/><path d="M25.8 1.6V9.5A3.2 3.2 0 0 0 29 12.7h8.4" fill="#fff" fill-opacity=".3"/><rect x="6.5" y="33.5" width="27" height="8.5" rx="4.25" fill="#000" fill-opacity=".18"/><text x="20" y="39.8" text-anchor="middle" font-size="5.8" font-weight="700" fill="#fff">'+(k==='SHA'?'SHA256':k)+'</text></svg>';
}
(async () => {
  const box = document.getElementById('box');
  try {
    const r = await fetch('/api/public/share/' + encodeURIComponent(id));
    const d = await r.json();
    if (!r.ok) { box.innerHTML = '<h1>无法访问</h1><div class="meta">' + esc(d.error || '分享链接不存在') + '</div>'; return; }
    if (d.expired) { box.innerHTML = '<div class="ic">' + docSvg(d.name) + '</div><h1>' + esc(d.name) + '</h1><div class="meta">该分享链接已过期</div>'; return; }
    const exp = d.expires_at && !String(d.expires_at).startsWith('0001') ? '有效期至 ' + new Date(d.expires_at).toLocaleString('zh-CN') : '长期有效';
    const isSha = /\.sha256$/.test(d.name);
    const isImg = /\.(png|jpe?g|gif|webp|svg|bmp|ico|avif)$/i.test(d.name);
    const urlCode = new URLSearchParams(location.search).get('code') || '';
    const imgUrl = '/s/' + encodeURIComponent(id) + '/download?inline=1' + (urlCode ? '&code=' + encodeURIComponent(urlCode) : '');
    box.innerHTML = '<div class="brand">GBackup 文件分享</div>'
      + (isImg && (!d.need_code || urlCode) ? '<div style="margin:0 auto 16px"><img src="' + imgUrl + '" style="max-width:100%;max-height:260px;border-radius:14px;box-shadow:0 4px 18px rgba(0,0,0,.1);display:block;margin:0 auto" alt=""></div>' : '<div class="ic">' + docSvg(d.name) + '</div>')
      + '<h1>' + esc(d.name) + '</h1>'
      + '<div class="meta"><span class="pill">' + bytes(d.size) + '</span><span class="pill">' + esc(exp) + '</span>' + (d.encrypted ? '<span class="pill orange">AES-256 加密</span>' : '') + '</div>'
      + (d.need_code ? '<input class="inp" id="code" placeholder="请输入提取码" autocomplete="off" autofocus>' : '')
      + '<div class="err" id="err" style="display:none"></div>'
      + '<button class="btn" id="dl">下载文件</button><button class="btn sec" id="dlx" style="display:none">取消下载</button>'
      + (isSha ? '<button class="btn sec" id="pv">在线查看校验内容</button><div id="pvb"></div>' : '')
      + (d.encrypted ? '<div class="note">此备份已使用 AES-256 加密，下载后需使用加密密码解密：<br><code>openssl enc -d -aes-256-cbc -pbkdf2 -iter 100000 -in ' + esc(d.name) + ' | zstd -d | tar -x</code></div>' : '');
    if (d.need_code && urlCode) { const ci = document.getElementById('code'); if (ci) ci.value = urlCode; }
    const getCode = () => (document.getElementById('code')?.value || '').trim();
    const showErr = m => { const e = document.getElementById('err'); e.textContent = m; e.style.display = m ? '' : 'none'; };
    const dl = document.getElementById('dl');
    let timer = 0;
    // Locked from the click until the file arrives, so that nobody downloads it twice.
    const lock = t => { dl.disabled = true; dl.classList.add('busy'); if (!dl.querySelector('.spin')) dl.innerHTML = '<span class="spin"></span><span></span>'; dl.lastChild.textContent = t; };
    const unlock = t => { clearInterval(timer); dl.disabled = false; dl.classList.remove('busy'); dl.textContent = t; };
    // Large files that no cache keeps near the visitor: several connections make up for the distance.
    const inParts = async u => {
      let handle;
      try { handle = await showSaveFilePicker({ suggestedName: d.name }); }
      catch (e) { if (e.name !== 'AbortError') return false; unlock('下载文件'); return true; }
      const p = newParts(d.name, d.size), x = document.getElementById('dlx');
      const leave = e => e.preventDefault();
      addEventListener('beforeunload', leave);
      x.style.display = ''; x.onclick = () => { p.cancelled = true; p.ctl.abort(); };
      const draw = () => {
        const v = speedOf(p.marks, p.got);
        lock(p.saving ? '正在保存…' : !p.got ? '正在准备下载…' : p.retrying ? '网络不稳，正在续传…' : Math.floor(p.got / p.size * 100) + '%' + (v > 0 ? ' · ' + bytes(v) + '/s' + timeLeft(p.size - p.got, v) : ''));
      };
      draw(); timer = setInterval(draw, 500);
      try { await fetchParts(u, handle, p); unlock('下载完成，重新下载'); }
      catch (e) { unlock('重新下载'); showErr(p.cancelled ? '已取消下载' : e instanceof TypeError ? '网络中断，下载失败' : e.message); }
      removeEventListener('beforeunload', leave); x.style.display = 'none';
      return true;
    };
    addEventListener('pageshow', e => { if (e.persisted) unlock('下载文件'); }); // back from an error page
    dl.onclick = async () => {
      if (dl.disabled) return;
      showErr('');
      const c = getCode();
      if (d.need_code && !c) { showErr('请输入提取码'); return; }
      const u = '/s/' + encodeURIComponent(id) + (d.cached ? '/start' : '/download') + (c ? '?code=' + encodeURIComponent(c) : '');
      lock('正在准备下载…');
      if (d.need_code) {
        try {
          const chk = await fetch(u + '&check=1');
          if (!chk.ok) { const j = await chk.json().catch(()=>({})); unlock('下载文件'); showErr(j.error || '提取码不正确'); return; }
        } catch (e) { unlock('下载文件'); showErr('网络连接失败，请重试'); return; }
      }
      if (!d.cached && typeof fetchParts === 'function' && canParts(d.size) && await inParts(u)) return;
      const t = Array.from(crypto.getRandomValues(new Uint8Array(8)), b => b.toString(16).padStart(2, '0')).join('');
      const began = Date.now();
      timer = setInterval(() => {
        if (document.cookie.includes('gb_dl_' + t + '=')) {
          clearInterval(timer);
          dl.classList.remove('busy'); dl.textContent = '已开始下载';
          setTimeout(() => unlock('重新下载'), d.cached ? 8000 : 4000);
        } else if (Date.now() - began > 90000) { unlock('重新下载'); showErr('等待时间较长，如果浏览器还没有开始下载，请再试一次'); }
      }, 300);
      location.href = u + (c ? '&' : '?') + 't=' + t;
    };
    const pv = document.getElementById('pv');
    if (pv) pv.onclick = async () => {
      showErr('');
      const c = getCode();
      if (d.need_code && !c) { showErr('请输入提取码'); return; }
      const u = '/s/' + encodeURIComponent(id) + '/download?inline=1' + (c ? '&code=' + encodeURIComponent(c) : '');
      const resp = await fetch(u);
      if (!resp.ok) { const j = await resp.json().catch(()=>({})); showErr(j.error || '读取失败'); return; }
      document.getElementById('pvb').innerHTML = '<pre class="pre">' + esc(await resp.text()) + '</pre>';
    };
  } catch (e) { box.innerHTML = '<h1>加载失败</h1><div class="meta">' + esc(e.message) + '</div>'; }
})();
</script>
</body>
</html>`
