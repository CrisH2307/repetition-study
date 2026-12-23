import { useEffect, useRef, useState } from 'react'
import { SIGNED_OUT, Today, TodayItem, User, WeekPlan, getToday, listClaims, getWeek, mayWake, me, redeem, signOut, startSession } from './api'
import { Session, TeachFlow } from './Teach'
import { Course, Courses, PageCheck } from './Course'
import { Shared } from './Share'
import { Face } from './Face'
import { CONSENT_VERSION, Consent, FeedbackCard, Guide, Settings, flag } from './Pilot'

const dayWord = { weekday: 'short', month: 'short', day: 'numeric' } as const
const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString()

/** "Due today", or "Due Mon, Nov 16"; soon = due within 2 days (or already late). */
export function dueText(iso: string, now = new Date()): { text: string; soon: boolean } {
  const d = new Date(iso)
  const soon = d.getTime() - now.getTime() <= 2 * 86400000
  return { soon, text: sameDay(d, now) || d < now ? 'Due today' : `Due ${d.toLocaleDateString(undefined, dayWord)}` }
}

/** Monday of the week holding `d`, as YYYY-MM-DD in local time. */
export function mondayOf(d = new Date()): string {
  const m = new Date(d.getFullYear(), d.getMonth(), d.getDate() - ((d.getDay() + 6) % 7))
  return `${m.getFullYear()}-${String(m.getMonth() + 1).padStart(2, '0')}-${String(m.getDate()).padStart(2, '0')}`
}

const hours = (h: number) => `${h.toFixed(1)} h`
const route = () => location.hash.slice(2).split('/') // "#/course/abc" -> ["course", "abc"]

export type Start = (concept_id: string, name: string) => Promise<void>

const PENDING_SHARE = 'sr:pending-share'
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** The API host sleeps when idle and can take about a minute to wake, so keep trying quietly for `ms`. */
async function untilAwake<T>(f: () => Promise<T>, ms: number): Promise<T> {
  const end = Date.now() + ms
  for (;;) {
    try { return await f() } catch (e) { if (!mayWake(e) || Date.now() >= end) throw e }
    await wait(3000)
  }
}

/** Every screen before sign-in: the name, one line about the app, then the state. */
function Gate({ children }: { children: React.ReactNode }) {
  return (
    <main className="gate">
      <Face />
      <h1>Space Repetition</h1>
      <p className="lead">Teach a topic to an AI student. Then see what to review.</p>
      {children}
    </main>
  )
}

/** Shown while the first request waits: quiet for 2 s, then says why it is slow. */
function Waking() {
  const [slow, setSlow] = useState(false)
  useEffect(() => { const t = setTimeout(() => setSlow(true), 2000); return () => clearTimeout(t) }, [])
  return (
    <Gate>
      {slow ? (
        <div className="card" role="status">
          <p><strong>Waking up the server.</strong> This can take a minute.</p>
          <p>It rests when nobody is using it. You do not need to refresh.</p>
          <div className="bar" role="progressbar" aria-label="Waking up the server" />
        </div>
      ) : <p className="loading">Loading...</p>}
    </Gate>
  )
}

export function App({ wakeMs = 120000 }: { wakeMs?: number }) {
  const [user, setUser] = useState<User | null | 'out' | 'bad-link' | 'down' | 'deleted'>(null)
  const [path, setPath] = useState(route)
  const [session, setSession] = useState<Session | null>(null)
  const [tries, setTries] = useState(0)
  const sessionRef = useRef<Session | null>(null) // read inside the hashchange listener
  const doneRef = useRef(false) // true once the report is showing: leaving then loses nothing
  sessionRef.current = session
  useEffect(() => {
    const out = () => setUser('out')
    const nav = () => {
      const r = route()
      if (sessionRef.current && r[0] !== 'teach') {
        // Back or a link while teaching: ask first, since the conversation is not saved
        if (doneRef.current || window.confirm('Leave this session? Your conversation so far will be lost.')) { sessionRef.current = null; setSession(null); setPath(r) }
        else history.pushState(null, '', '#/teach')
        return
      }
      setPath(r)
    }
    window.addEventListener(SIGNED_OUT, out)
    window.addEventListener('hashchange', nav)
    return () => { window.removeEventListener(SIGNED_OUT, out); window.removeEventListener('hashchange', nav) }
  }, [])
  useEffect(() => {
    // cmd/invite prints <site>/invite#<token>; the hash keeps the token out of server logs
    const token = location.pathname === '/invite' ? location.hash.slice(1) : ''
    if (location.hash.startsWith('#/shared/')) sessionStorage.setItem(PENDING_SHARE, location.hash) // survive sign-in
    if (location.hash === '#/teach') history.replaceState(null, '', '#/') // a reload loses the session
    if (token) {
      untilAwake(() => redeem(token), wakeMs).then(() => me()).then((u) => {
        const back = sessionStorage.getItem(PENDING_SHARE)
        sessionStorage.removeItem(PENDING_SHARE)
        history.replaceState(null, '', '/' + (back ?? '')); setPath(route()); setUser(u)
      }, (e) => setUser(mayWake(e) ? 'down' : 'bad-link'))
    } else untilAwake(me, wakeMs).then((u) => { sessionStorage.removeItem(PENDING_SHARE); setUser(u) }, () => setUser((u) => (u === 'out' ? u : 'down'))) // a 401 already said 'out'
  }, [tries])

  if (user === null) return <Waking />
  if (user === 'down') {
    return (
      <Gate>
        <div className="card" role="alert">
          <p><strong>We could not reach the server.</strong></p>
          <p>It may still be starting up, or your connection may be off. Your work is saved.</p>
          <button onClick={() => { setUser(null); setTries((n) => n + 1) }}>Try again</button>
        </div>
      </Gate>
    )
  }
  if (user === 'out' || user === 'bad-link' || user === 'deleted') {
    return (
      <Gate>
        <div className="card" role="status">
          {user === 'deleted' ? <p><strong>Your account was deleted.</strong></p>
            : user === 'bad-link'
            ? <p><strong>This link does not work.</strong> It may have been cancelled or mistyped. Ask the person who sent it for a new one.</p>
            : <p><strong>You are signed out.</strong> To sign in, open the invite link you were sent.</p>}
        </div>
      </Gate>
    )
  }

  const out = () => signOut().finally(() => setUser('out'))
  if (user.consent_version !== CONSENT_VERSION) return <Consent user={user} onDone={() => setUser({ ...user, consent_version: CONSENT_VERSION })} onSignOut={out} />

  const start: Start = async (concept_id, name) => {
    const id = (await startSession(concept_id)).id
    doneRef.current = false
    setSession({ id, concept_id, name })
    location.hash = '#/teach' // one history entry for the session, so Back leaves it (after a confirm)
  }
  if (session) {
    return <main className="flow"><TeachFlow session={session} onReport={() => { doneRef.current = true }} onExit={() => { sessionRef.current = null; setSession(null); location.hash = '#/' }} /></main>
  }
  const [page, id] = path
  return (
    <>
      <nav className="tabs" aria-label="Main">
        <span className="brand">Space Repetition</span>
        <a href="#/" aria-current={!page || undefined}><Icon d={ICON.today} />Today</a>
        <a href="#/courses" aria-current={['courses', 'course', 'upload', 'page'].includes(page) || undefined}><Icon d={ICON.courses} />Courses</a>
        <a href="#/week" aria-current={page === 'week' || undefined}><Icon d={ICON.week} />Week</a>
        <a href="#/settings" aria-current={page === 'settings' || undefined}><Icon d={ICON.settings} />Settings</a>
      </nav>
      <main>
        {page === 'week' ? <Week />
          : page === 'courses' ? <Courses />
          : page === 'course' ? <Course id={id} start={start} />
          : page === 'shared' ? <Shared key={id} token={id} />
          : page === 'upload' ? <PageCheck uploadId={id} />
          : page === 'page' ? <PageCheck pageId={id} />
          : page === 'settings' ? <Settings onDeleted={() => { location.hash = ''; setUser('deleted') }} onSignOut={out} />
          : <TodayView start={start} user={user} />}
      </main>
    </>
  )
}

// Tab icons: 24 px grid, one 2 px round stroke.
const ICON = {
  today: 'M4 6l1.5 1.5L8.5 4.5M4 12l1.5 1.5L8.5 10.5M4 18l1.5 1.5L8.5 16.5M12 6h8M12 12h8M12 18h8',
  courses: 'M12 6.5C10.5 5 8 4.5 4 4.5v13c4 0 6.5.5 8 2 1.5-1.5 4-2 8-2v-13c-4 0-6.5.5-8 2zM12 6.5v13',
  week: 'M4.5 6.5h15v13h-15zM4.5 10.5h15M8.5 4v4M15.5 4v4',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M17 7a2 2 0 1 1-4 0 2 2 0 0 1 4 0zM11 17a2 2 0 1 1-4 0 2 2 0 0 1 4 0z',
}
const Icon = ({ d }: { d: string }) => (
  <svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d={d} /></svg>
)

/** Start button with its own busy and error state. `quiet` is the outlined look, for every row but the next one to do. */
export function StartButton({ id, name, start, quiet, course }: { id: string; name: string; start: Start; quiet?: boolean; course?: string }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [noKey, setNoKey] = useState(false)
  const go = async () => {
    setBusy(true); setErr(''); setNoKey(false)
    try {
      // Finish needs at least one required key idea to grade, so do not open a session without one
      if (!(await listClaims(id)).some((c) => c.required)) { setNoKey(true); setBusy(false); return }
      await start(id, name)
    } catch { setErr('We could not start. Please try again.'); setBusy(false) }
  }
  return (
    <span>
      <button className={quiet ? 'plain' : undefined} disabled={busy} aria-label={`Start ${name}`} onClick={go}>Start</button>
      {noKey && <span className="error" role="alert">{course ? <a href={`#/course/${course}`}>Add a key idea first</a> : 'Add a key idea first'}</span>}
      {err && <span className="error" role="alert">{err}</span>}
    </span>
  )
}

function LoadError({ text, retry }: { text: string; retry: () => void }) {
  return <div className="error" role="alert"><p>{text}</p><button className="plain" onClick={retry}>Try again</button></div>
}

function HoursBox({ rows, title }: { rows: { subject_id: string; name: string; hours_used: number; hours_budget: number; reason: string }[]; title: string }) {
  return (
    <aside className="budget" aria-label={title}>
      <h3>{title}</h3>
      {rows.map((c) => (
        <div key={c.subject_id} className="hours">
          <div className="row"><span>{c.name}</span><strong>{c.hours_used.toFixed(1)} / {hours(c.hours_budget)}</strong></div>
          <progress max={c.hours_budget || 1} value={Math.min(c.hours_used, c.hours_budget || 1)} aria-label={`${c.name} hours`} />
          {c.reason && <div className="note">{c.reason}</div>}
        </div>
      ))}
    </aside>
  )
}

function TodayView({ start, user }: { start: Start; user: User }) {
  const [t, setT] = useState<Today | null>(null)
  const [err, setErr] = useState('')
  const load = () => { setErr(''); getToday().then(setT, (e) => setErr(`We could not load today. ${e.message}`)) }
  useEffect(load, [])
  if (err) return <LoadError text={err} retry={load} />
  if (!t) return <p className="loading">Loading...</p>
  const items = t.courses.flatMap((c) => c.items)
  const minutes = t.courses.reduce((n, c) => n + c.minutes, 0)
  return (
    <div className="todayview">
      <header>
        <h1>{items.length ? <><span>{minutes} min today,</span> <span>{items.length} {items.length === 1 ? 'topic' : 'topics'}</span></> : 'Nothing due today'}</h1>
        <p className="sub">{new Date().toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' })}</p>
      </header>
      <div className="queue">
        {t.courses.length === 0 && <p>Nothing to study today. <a href="#/courses">Add a course</a></p>}
        {t.courses.map((c) => (
          <section key={c.subject_id}>
            <h2 className="group">{c.name} <small>{c.minutes} min</small></h2>
            <ul className="rows">
              {c.items.length === 0 && <li className="topic"><small>Nothing due in this course today.</small></li>}
              {c.items.map((it) => <TopicRow key={it.concept_id + it.kind} it={it} start={start} next={it === items[0]} />)}
            </ul>
          </section>
        ))}
      </div>
      <div className="side">
        {t.study_time.length > 0 && <HoursBox rows={t.study_time} title="Study Time" />}
        <Guide user={user} hasCourse={t.courses.length > 0} />
        <details className="quiet"><summary>One question about the app (optional)</summary><FeedbackCard /></details>
      </div>
    </div>
  )
}

/** One topic to do. `next` is the first one: it leads the screen, and has the only filled Start. */
function TopicRow({ it, start, next }: { it: TodayItem; start: Start; next: boolean }) {
  const due = dueText(it.due_at)
  return (
    <li className={next ? `topic next${it.concept_name.length > 26 ? ' long' : ''}` : 'topic'}>
      <div><strong>{it.concept_name}</strong>
        <div><span className={it.kind === 'teach' ? 'chip teach' : 'chip'}>{it.kind === 'teach' ? 'Teach' : 'Recall'}</span>
          <small>{it.minutes} min. </small><small className={due.soon ? 'soon' : ''}>{due.text}</small></div>
        {it.reason && <div className="note">{it.reason}</div>}</div>
      <StartButton id={it.concept_id} name={it.concept_name} start={start} quiet={!next} course={it.subject_id} />
    </li>
  )
}

function Week() {
  const [w, setW] = useState<WeekPlan | null>(null)
  const [err, setErr] = useState('')
  const load = () => { setErr(''); getWeek(mondayOf()).then(setW, (e) => setErr(`We could not load this week. ${e.message}`)) }
  useEffect(load, [])
  if (err) return <LoadError text={err} retry={load} />
  if (!w) return <p className="loading">Loading...</p>
  const first = new Date(w.week_start)
  const last = new Date(first.getTime() + 6 * 86400000)
  const md = { month: 'short', day: 'numeric' } as const
  const now = new Date()
  return (
    <>
      <h1>{first.toLocaleDateString(undefined, md)} to {last.toLocaleDateString(undefined, md)}</h1>
      <HoursBox rows={w.courses} title="Hours per course" />
      <h2>Schedule</h2>
      <ul className="rows days">
        {w.days.map((d) => {
          const today = sameDay(new Date(d.date), now)
          const mins = d.items.reduce((n, it) => n + it.minutes, 0)
          return (
            <li key={d.date} className={`day${today ? ' today' : ''}`} aria-current={today ? 'date' : undefined}>
              <div className="row dayhead">
                <strong>{new Date(d.date).toLocaleDateString(undefined, { weekday: 'long', ...md })}</strong>
                {today && <span className="chip teach">Today</span>}
                {mins > 0 && <small>{mins} min</small>}
              </div>
              {d.items.length === 0 ? <small>Nothing planned.</small> : (
                <ul>{d.items.map((it) => <li key={it.concept_id + it.kind}>{it.concept_name}: {it.kind === 'teach' ? 'teach' : 'recall'}, {it.minutes} min</li>)}</ul>
              )}
            </li>
          )
        })}
      </ul>
      {w.notes.length > 0 && <><h2>Notes</h2><ul>{w.notes.map((n, i) => <li key={i}>{n}</li>)}</ul></>}
    </>
  )
}
