package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Usage struct {
	Input  int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	Output int64 `json:"output_tokens"`
	Reason int64 `json:"reasoning_output_tokens"`
	Total  int64 `json:"total_tokens"`
}
type Row struct {
	Date, Session, Model, Effort, Prompt, Project string
	U                                             Usage
}
type Event struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}
type QuotaWindow struct {
	Used    *float64 `json:"used_percent"`
	Minutes int      `json:"window_minutes"`
	Reset   int64    `json:"resets_at"`
}
type Quota struct {
	ID        string       `json:"limit_id"`
	Primary   *QuotaWindow `json:"primary"`
	Secondary *QuotaWindow `json:"secondary"`
}
type QuotaReading struct {
	ID     string
	Date   time.Time
	Window QuotaWindow
}
type Payload struct {
	Rate                              *Quota `json:"rate_limits"`
	Type, Model, Effort, Message, Cwd string
	Content                           []struct{ Type, Text string } `json:"content"`
	Role                              string                        `json:"role"`
	ReasoningEffort                   string                        `json:"reasoning_effort"`
	Info                              *struct {
		Total Usage `json:"total_token_usage"`
		Last  Usage `json:"last_token_usage"`
	} `json:"info"`
}

func diff(a, b Usage) Usage {
	return Usage{a.Input - b.Input, a.Cached - b.Cached, a.Output - b.Output, a.Reason - b.Reason, a.Total - b.Total}
}
func add(a, b Usage) Usage {
	return Usage{a.Input + b.Input, a.Cached + b.Cached, a.Output + b.Output, a.Reason + b.Reason, a.Total + b.Total}
}
func scan(root string) (rows []Row, files int, warnings int, quotas map[string]QuotaReading) {
	rows = make([]Row, 0)
	quotas = make(map[string]QuotaReading)
	filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			warnings++
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		files++
		f, e := os.Open(path)
		if e != nil {
			warnings++
			return nil
		}
		defer f.Close()
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 65536), 32*1024*1024)
		var prev Usage
		project := ""
		var r Row
		active := false
		model, effort := "לא ידוע", "לא ידוע"
		flush := func() {
			if r.U.Total > 0 || r.U.Input > 0 || r.U.Output > 0 {
				r.Project = project
				r.Prompt = clean(r.Prompt)
				rows = append(rows, r)
			}
		}
		for s.Scan() {
			var ev Event
			var p Payload
			if json.Unmarshal(s.Bytes(), &ev) != nil || json.Unmarshal(ev.Payload, &p) != nil {
				continue
			}
			if ev.Type == "event_msg" && p.Type == "token_count" && p.Rate != nil {
				stamp, err := time.Parse(time.RFC3339Nano, ev.Timestamp)
				id := p.Rate.ID
				if id == "" {
					id = "codex"
				}
				if err == nil {
					for _, w := range []*QuotaWindow{p.Rate.Primary, p.Rate.Secondary} {
						if w == nil || w.Used == nil || *w.Used < 0 || *w.Used > 100 || w.Minutes <= 0 {
							continue
						}
						k := fmt.Sprintf("%s/%d", id, w.Minutes)
						if old, ok := quotas[k]; !ok || stamp.After(old.Date) {
							quotas[k] = QuotaReading{id, stamp, *w}
						}
					}
				}
			}
			if p.Cwd != "" {
				project = filepath.Base(filepath.Clean(p.Cwd))
			}
			if ev.Type == "turn_context" {
				if p.Model != "" {
					model = p.Model
				}
				if p.Effort != "" {
					effort = p.Effort
				} else if p.ReasoningEffort != "" {
					effort = p.ReasoningEffort
				}
				if active {
					r.Model = model
					r.Effort = effort
				}
			}
			if ev.Type == "response_item" && p.Type == "message" && p.Role == "user" {
				var parts []string
				for _, c := range p.Content {
					if c.Type == "input_text" && c.Text != "" {
						parts = append(parts, c.Text)
					}
				}
				msg := strings.Join(parts, "\n")
				if msg != "" && !strings.HasPrefix(msg, "# AGENTS.md") && !strings.HasPrefix(msg, "<environment_context>") && (!active || r.Prompt != msg) {
					flush()
					r = Row{Date: ev.Timestamp, Session: filepath.Base(path), Model: model, Effort: effort, Prompt: msg}
					active = true
				}
			}
			if ev.Type == "event_msg" && p.Type == "user_message" {
				if active && r.Prompt == p.Message {
					continue
				}
				flush()
				r = Row{Date: ev.Timestamp, Session: filepath.Base(path), Model: model, Effort: effort, Prompt: p.Message}
				active = true
			}
			if ev.Type == "event_msg" && p.Type == "token_count" && p.Info != nil {
				u := p.Info.Total
				if u.Total == 0 && u.Input == 0 && u.Output == 0 {
					continue
				}
				delta := diff(u, prev)
				if delta.Total < 0 || delta.Input < 0 || delta.Output < 0 || delta.Cached < 0 || delta.Reason < 0 {
					warnings++
					prev = u
					continue
				}
				prev = u
				if !active {
					r = Row{Date: ev.Timestamp, Session: filepath.Base(path), Model: model, Effort: effort, Prompt: "ללא הודעה מזוהה"}
					active = true
				}
				r.U = add(r.U, delta)
			}
		}
		flush()
		if s.Err() != nil {
			warnings++
		}
		return nil
	})
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return
}

var paths = regexp.MustCompile(`(?i)[a-z]:[\\/][^\s<>"|]+|/(?:home|Users|mnt|tmp|workspace)/[^\s<>"|]+`)

func clean(s string) string {
	s = paths.ReplaceAllString(s, "[path]")
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 400 {
		s = string([]rune(s)[:400]) + "…"
	}
	return s
}
func main() {
	home, _ := os.UserHomeDir()
	base := os.Getenv("CODEX_HOME")
	if base == "" {
		base = filepath.Join(home, ".codex")
	}
	root := filepath.Join(base, "sessions")
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		fmt.Println(e)
		return
	}
	defer l.Close()
	b := make([]byte, 24)
	if _, e = rand.Read(b); e != nil {
		panic(e)
	}
	key := hex.EncodeToString(b)
	prefix := "/" + key + "/"
	mux := http.NewServeMux()
	mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != l.Addr().String() || r.Method != "GET" {
			http.Error(w, "Forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.URL.Path == prefix+"data" {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" { http.Error(w, "Forbidden", http.StatusForbidden); return }
			rows, n, warn, quotas := scan(root)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"rows": rows, "files": n, "warnings": warn, "quotas": quotas})
			return
		}
		if r.URL.Path != prefix {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, page)
	})
	url := "http://" + l.Addr().String() + prefix
	fmt.Println("Codex Token Meter 1.8:", url)
	fmt.Println("Close this window to stop.")
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	http.Serve(l, mux)
}

const page = `<!doctype html><html lang="he" dir="rtl"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>TokenMeter 1.8</title><style>
:root{color-scheme:light;--bg:#f1f5fa;--panel:#fff;--ink:#172338;--muted:#53647a;--line:#dce4ed;--accent:#176b93;--soft:#e8f1f8}html[data-theme=dark]{color-scheme:dark;--bg:#10151f;--panel:#1b2432;--ink:#e8eef8;--muted:#a9b7ca;--line:#344256;--accent:#80d4fa;--soft:#26364a}@media(prefers-color-scheme:dark){html:not([data-theme=light]){color-scheme:dark;--bg:#10151f;--panel:#1b2432;--ink:#e8eef8;--muted:#a9b7ca;--line:#344256;--accent:#80d4fa;--soft:#26364a}}*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:15px Arial,sans-serif}main{max-width:1250px;margin:auto;padding:24px}header,.row,nav,.tools{display:flex;align-items:center;gap:10px;flex-wrap:wrap}header{justify-content:space-between}h1{font-size:26px;margin:0}h2{font-size:19px}small,p.note{color:var(--muted)}nav{margin:24px 0;border-bottom:1px solid var(--line);padding-bottom:12px}button,select,input{font:inherit;background:var(--panel);color:var(--ink);border:1px solid var(--line);border-radius:8px;padding:10px}button{cursor:pointer}button.active{background:var(--soft);color:var(--accent);font-weight:bold}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:12px}.card,article{background:var(--panel);border:1px solid var(--line);border-radius:13px;padding:16px}.num{font-size:30px;font-weight:bold;color:var(--accent);margin:8px 0;font-variant-numeric:tabular-nums}.chart{display:flex;gap:12px;align-items:end;height:155px;margin-top:15px}.day{flex:1;text-align:center;min-width:0}.stick{background:var(--accent);border-radius:5px 5px 0 0;margin:5px auto;width:65%;min-height:2px}.task{margin:8px 0}.task .row{justify-content:space-between;flex-wrap:nowrap}.name{min-width:0;flex:1;overflow-wrap:anywhere}.amount{font-size:21px;color:var(--accent);font-weight:bold;white-space:nowrap}.bar{height:5px;background:var(--soft);border-radius:5px;margin:10px 0;overflow:hidden}.bar i{display:block;background:var(--accent);height:100%}summary{cursor:pointer;color:var(--muted);font-size:13px}details{margin-top:10px}.tools input{flex:1;min-width:150px}table{width:100%;border-collapse:collapse}td,th{text-align:start;padding:12px;border-bottom:1px solid var(--line)}.scroll{overflow:auto}.note{line-height:1.6}footer{margin-top:25px} [hidden]{display:none!important}
</style><main><header><div><h1>TokenMeter <small>1.8</small></h1><small id="status"></small></div><div class="row"><select id="lang"><option value="he">עברית</option><option value="en">English</option></select><select id="theme"><option value="auto">System / מערכת</option><option value="dark">Dark / כהה</option><option value="light">Light / בהיר</option></select><button id="privacy" title="Hide prompt text"></button><button id="refresh"></button></div></header><nav id="nav"></nav><div id="content"></div><footer><p class="note" id="note"></p></footer></main><script>
const $=id=>document.getElementById(id),fmt=n=>Number(n||0).toLocaleString('en-US'),esc=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));let privacy=localStorage.privacy==='true';let lang=localStorage.lang||'he',tab=0,data={rows:[]},q='',project='',kind='user',limit=25;const tr=(h,e)=>lang==='he'?h:e;const fresh=r=>Math.max(0,r.U.input_tokens-r.U.cached_input_tokens)+r.U.output_tokens;const total=r=>r.U.total_tokens;const sum=(a,f)=>a.reduce((s,r)=>s+f(r),0);const user=r=>r.Prompt!=='ללא הודעה מזוהה'&&!/auto-review/i.test(r.Model);const date=r=>new Date(r.Date);const day=d=>d.getFullYear()+'-'+(d.getMonth()+1)+'-'+d.getDate();const proj=r=>r.Project||tr('לא מזוהה','Unknown');const title=r=>privacy?tr('תוכן ההודעה מוסתר','Prompt hidden'):r.Prompt==='ללא הודעה מזוהה'?tr('משימה לא מזוהה','Unidentified task'):r.Prompt.replace(/\s+/g,' ').slice(0,110)||tr('ללא כותרת','Untitled');const card=(label,n,sub='')=>'<div class="card"><small>'+label+'</small><div class="num">'+fmt(n)+'</div><small>'+sub+'</small></div>';function tasks(a){let max=Math.max(1,...a.map(fresh));return a.map(r=>'<article class="task"><div class="row"><div class="name"><b>'+esc(title(r))+'</b><br><small>'+esc(date(r).toLocaleString())+' · '+esc(r.Model)+' / '+esc(r.Effort)+' · '+esc(proj(r))+'</small></div><div class="amount">'+fmt(fresh(r))+'</div></div><div class="bar"><i style="width:'+fresh(r)/max*100+'%"></i></div><details><summary>'+tr('פירוט · כולל מטמון: ','Details · including cache: ')+fmt(total(r))+'</summary><p>'+(privacy?tr('תוכן ההודעה מוסתר','Prompt hidden'):esc(r.Prompt))+'</p><div class="grid">'+card(tr('קלט חדש','New input'),Math.max(0,r.U.input_tokens-r.U.cached_input_tokens))+card(tr('מטמון','Cached input'),r.U.cached_input_tokens)+card(tr('פלט','Output'),r.U.output_tokens)+card(tr('מתוך הפלט: חשיבה','Of output: reasoning'),r.U.reasoning_output_tokens)+'</div></details></article>').join('')||'<p>'+tr('אין רשומות','No records')+'</p>'}function table(a,key){let m=new Map;for(let r of a){let k=key(r),v=m.get(k)||[];v.push(r);m.set(k,v)}return '<div class="card scroll"><table><thead><tr>'+[tr('קבוצה','Group'),tr('משימות','Tasks'),tr('ללא מטמון','Excluding cache'),tr('ממוצע למשימה','Average per task'),tr('כולל מטמון','Including cache')].map(x=>'<th>'+x+'</th>').join('')+'</tr></thead><tbody>'+[...m].sort((a,b)=>sum(b[1],fresh)-sum(a[1],fresh)).map(([k,v])=>'<tr><td>'+esc(k)+'</td><td>'+v.length+'</td><td>'+fmt(sum(v,fresh))+'</td><td>'+fmt(Math.round(sum(v,fresh)/v.length))+'</td><td>'+fmt(sum(v,total))+'</td></tr>').join('')+'</tbody></table></div>'}function windowStart(w){return w.resets_at&&w.window_minutes?new Date((w.resets_at-w.window_minutes*60)*1000):null}function weekly(){return Object.values(data.quotas||{}).filter(r=>r.ID==="codex"&&r.Window.window_minutes===10080&&r.Window.resets_at*1000>Date.now()).sort((a,b)=>new Date(b.Date)-new Date(a.Date))[0]}function duration(m){let d=Math.floor(m/1440),h=Math.floor(m%1440/60),n=m%60;return [d?d+' '+tr('ימים','days'):'',h?h+' '+tr('שעות','hours'):'',n+' '+tr('דקות','minutes')].filter(Boolean).join(' · ')}function quotaColor(n){return n<=10?'#e05252':n<=30?'#d99024':'#299b68'}function quotaPanel(){let a=Object.values(data.quotas||{}).sort((a,b)=>a.ID.localeCompare(b.ID)||a.Window.window_minutes-b.Window.window_minutes);return '<h2>'+tr('מכסת שימוש — נתונים מהיומן','Usage limits — recorded data')+'</h2><p class="note">'+tr('הנתונים הם תמונת מצב אחרונה מהיומן, לא בדיקה חיה של החשבון.','Latest logged snapshot, not a live account check.')+' <a style="color:var(--accent)" href="https://chatgpt.com/codex/settings/usage" target="_blank" rel="noopener noreferrer">'+tr('לוח שימוש רשמי','Official usage dashboard')+'</a></p><div class="grid">'+(a.map(r=>{let w=r.Window,used=w.used_percent,left=Math.max(0,Math.min(100,100-used)),reset=w.resets_at?new Date(w.resets_at*1000):null,expired=reset&&reset<=new Date(),old=Date.now()-new Date(r.Date)>1800000, label=w.window_minutes===300?tr('5 שעות','5 hours'):w.window_minutes===10080?tr('שבוע','Week'):w.window_minutes+' '+tr('דקות','minutes');let start=windowStart(w),observed=start?(data.rows||[]).filter(t=>date(t)>=start&&date(t)<=new Date(r.Date)):null;let count=observed?sum(observed,fresh):0,estimate=!expired&&r.ID==='codex'&&Number.isFinite(used)&&used>=5&&used<=100&&count>0?count*100/used:null;let remaining=reset?Math.max(0,Math.ceil((reset-Date.now())/60000)):null;return '<div class="card"><small>'+esc(r.ID)+' · '+label+'</small><div class="num" style="color:'+ (expired?'var(--muted)':quotaColor(left)) +'">'+(expired?tr('לא זמין','Unavailable'):left.toFixed(1)+'% '+tr('נותרו','remaining'))+'</div><div class="bar"><i style="width:'+(expired?0:left)+'%;background:'+(expired?'var(--muted)':quotaColor(left))+'"></i></div><p>'+used.toFixed(1)+'% '+tr('נוצלו במדידה האחרונה','used at last reading')+'</p>'+(observed?'<p>'+tr('טוקנים שנוצלו (ללא מטמון): ','Tokens used (excluding cache): ')+'<b>'+fmt(sum(observed,fresh))+'</b><br><small>'+tr('לפי משימות מתועדות בחלון עד המדידה','Logged tasks in window through snapshot')+'</small></p>':'')+(estimate!==null?'<p>'+tr('טוקנים משוערים שנותרו: ','Estimated tokens remaining: ')+'<b>~'+fmt(Math.round(estimate*left/100))+'</b><br>'+tr('מכסה כוללת משוערת: ','Estimated total allowance: ')+'~'+fmt(Math.round(estimate))+'</p><small>'+tr('הערכה בלבד לפי קצב הצריכה המתועד; אינה מכסה רשמית ועשויה להשתנות לפי מודל, מטמון ושימוש חסר ביומן.','Estimate only from logged usage; not an official allowance and may vary with model, cache and missing usage.')+'</small>':'<small>'+tr('טוקנים שנותרו: אין מספיק נתונים להערכה','Tokens remaining: insufficient data for estimate')+'</small>')+'<br><small>'+tr('מכסת טוקנים רשמית: לא זמינה ביומן','Official token allowance: unavailable in logs')+'</small><br><small>'+tr('נמדד: ','Recorded: ')+esc(new Date(r.Date).toLocaleString())+'</small><p>'+ (reset?tr('איפוס מדווח: ','Reported reset: ')+esc(reset.toLocaleString())+(expired?'': ' · '+tr('זמן עד לאיפוס: ','Time until reset: ')+duration(remaining)):tr('מועד איפוס לא זמין','Reset unavailable'))+'</p>'+(expired||old?'<p class="note">'+tr('נתון ישן — נדרש עדכון מ-Codex','Stale reading — Codex update needed')+'</p>':left<20?'<p>'+tr('נותרו פחות מ-20%','Less than 20% remaining')+'</p>':'')+'</div>'}).join('')||'<div class="card">'+tr('לא נמצאו נתוני מכסה ביומנים.','No quota data found in logs.')+'</div>')+'</div>'}function render(){document.documentElement.lang=lang;document.documentElement.dir=lang==='he'?'rtl':'ltr';$('refresh').textContent=tr('רענון','Refresh');$('privacy').textContent=privacy?tr('הצג תוכן','Show prompts'):tr('הסתר תוכן','Hide prompts');$('status').textContent=tr('מקומי בלבד · יומנים: ','Local only · logs: ')+(data.files||0)+tr(' · אזהרות קריאה: ',' · read warnings: ')+(data.warnings||0);$('note').textContent=tr('ללא מטמון = קלט חדש + פלט. זה אינו אחוז מהמכסה. החשיבה כלולה בפלט. זיהוי משימות ופרויקטים תלוי ביומנים; משימות אוטומטיות או לא מזוהות אינן נכללות בהשוואה כברירת מחדל.','Excluding cache = new input + output, not quota usage. Reasoning is included in output. Task and project attribution depends on logs; unidentified and automated tasks are excluded by default.');$('nav').innerHTML=[tr('סקירה','Overview'),tr('משימות','Tasks'),tr('פרויקטים','Projects'),tr('השוואות','Compare'),tr('הגדרות','Settings')].map((x,i)=>'<button class="'+(tab===i?'active':'')+'" onclick="tab='+i+';render()">'+x+'</button>').join('');let all=data.rows||[],a=all.filter(user),today=a.filter(r=>day(date(r))===day(new Date())),days=Array.from({length:7},(_,i)=>{let w=weekly(),d=w?windowStart(w.Window):new Date();if(!w)d.setDate(d.getDate()-d.getDay());d.setDate(d.getDate()+i);let rows=all.filter(r=>day(date(r))===day(d)&&(!w||date(r)>=windowStart(w.Window)&&date(r)<new Date(w.Window.resets_at*1000)));return {d,n:sum(rows,fresh)}}),max=Math.max(1,...days.map(x=>x.n));let h='';if(tab===0){h=quotaPanel()+'<h2>'+tr('צריכת טוקנים לפי משימות','Task token usage')+'</h2><div class="grid">'+card(tr('משימה אחרונה · ללא מטמון','Latest task · excluding cache'),a.length?fresh(a[0]):0)+card(tr('היום · ללא מטמון','Today · excluding cache'),sum(today,fresh))+card(tr('משימות היום','Tasks today'),today.length)+card(tr('שבוע מוצג · ללא מטמון','Displayed week · excluding cache'),days.reduce((s,x)=>s+x.n,0))+'</div><h2>'+(weekly()?tr('ימי המכסה השבועית · לפי תחילת החלון','Quota week · from window start'):tr('שבוע קלנדרי · מיום ראשון','Calendar week · from Sunday'))+'</h2><div class="card chart" dir="'+(lang==='he'?'rtl':'ltr')+'">'+days.map(x=>'<div class="day" title="'+fmt(x.n)+'"><small>'+fmt(x.n)+'</small><div class="stick" style="height:'+Math.round(x.n/max*95)+'px"></div><small>'+x.d.toLocaleDateString(lang,{weekday:'short',day:'numeric',month:'numeric'})+'</small></div>').join('')+'</div><h2>'+tr('משימות אחרונות','Recent tasks')+'</h2>'+tasks(a.slice(0,5))}if(tab===1){h='<div class="tools"><input id="search" placeholder="'+tr('חיפוש','Search')+'" value="'+esc(q)+'"><select id="kind"><option value="user">'+tr('משימות משתמש','User tasks')+'</option><option value="all">'+tr('הכל','All')+'</option><option value="other">'+tr('אוטומטי / לא מזוהה','Automatic / unknown')+'</option></select><select id="project"><option value="">'+tr('כל הפרויקטים','All projects')+'</option>'+[...new Set(all.map(proj))].map(x=>'<option>'+esc(x)+'</option>').join('')+'</select><select id="limit"><option>10</option><option>25</option><option>100</option><option>1000</option></select></div><div id="results"></div>'}if(tab===2)h=table(a,proj);if(tab===3)h='<p class="note">'+tr('ממוצעים אינם השוואה של משימות זהות.','Averages do not compare identical tasks.')+'</p>'+table(a,r=>r.Model+' / '+r.Effort);if(tab===4)h='<div class="card"><p>'+tr('רענון אוטומטי כל 30 שניות כאשר החלון פתוח.','Auto refresh every 30 seconds while open.')+'</p><p>'+tr('הנתונים נקראים מקומית. נתיבים נפוצים מוסתרים מתצוגת ההודעות; עדיין ייתכן מידע אישי בתוכן.','Data is read locally. Common paths are masked; prompts may still contain personal information.')+'</p><button id="export">'+tr('ייצוא CSV ללא תוכן הודעות','Export CSV without prompts')+'</button></div>';$('content').innerHTML=h;if(tab===1){$('kind').value=kind;$('project').value=project;$('limit').value=limit;const filter=()=>{q=$('search').value;kind=$('kind').value;project=$('project').value;limit=+$('limit').value;let v=all.filter(r=>(kind==='all'||(kind==='user')===user(r))&&(!project||proj(r)===project)&&(r.Prompt+' '+r.Model+' '+proj(r)).toLowerCase().includes(q.toLowerCase()));$('results').innerHTML='<p class="note">'+v.length+' '+tr('רשומות','records')+'</p>'+tasks(v.slice(0,limit))};for(let id of ['search','kind','project','limit'])$(id).oninput=filter;filter()}if(tab===4)$('export').onclick=()=>{let csv='date,model,effort,new_input,cached,output,reasoning,total\n'+all.map(r=>[r.Date,r.Model,r.Effort,Math.max(0,r.U.input_tokens-r.U.cached_input_tokens),r.U.cached_input_tokens,r.U.output_tokens,r.U.reasoning_output_tokens,total(r)].map(v=>'"'+String(v).replace(/^[=+@-]/,"'$&").replace(/"/g,'""')+'"').join(',')).join('\n');let u=URL.createObjectURL(new Blob([csv],{type:'text/csv'})),el=document.createElement('a');el.href=u;el.download='tokenmeter.csv';el.click();setTimeout(()=>URL.revokeObjectURL(u),1000)}}async function load(){try{let r=await fetch('data');if(!r.ok)throw Error(r.status);data=await r.json();render()}catch(e){$('status').textContent=tr('שגיאת טעינה','Load error')}}$('lang').value=lang;$('lang').onchange=()=>{lang=$('lang').value;localStorage.lang=lang;render()};$('theme').value=localStorage.theme||'auto';document.documentElement.dataset.theme=$('theme').value;$('theme').onchange=()=>{localStorage.theme=$('theme').value;document.documentElement.dataset.theme=$('theme').value};$('refresh').onclick=load;$('privacy').onclick=()=>{privacy=!privacy;localStorage.privacy=String(privacy);render()};render();load();setInterval(()=>{if(!document.hidden&&tab!==1&&!document.querySelector('details[open]'))load()},30000);
</script></html>
`