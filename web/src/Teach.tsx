import { useEffect, useRef, useState } from 'react'
import { Math } from './Math'
import { Face } from './Face'
import { Claim, Label, Report, SelfRating, dispute, finish, listClaims, saveSelfGrades, sendTurn } from './api'

export const WORDS: Record<Label, string> = {
  supported: 'Correct',
  partial: 'Partly right',
  contradicted: 'Not right',
  absent: 'Not mentioned',
}
const RATINGS: [SelfRating, string][] = [['right', 'Right'], ['not_sure', 'Not sure'], ['wrong', 'Wrong']]
const RATING_WORD = Object.fromEntries(RATINGS) as Record<SelfRating, string>

// Files import a component named Math, so avoid the global Math here
const fmtTime = (n: number) => `${(n - (n % 60)) / 60}:${String(n % 60).padStart(2, '0')}`
const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' })

/** Weekday and date for the date box, where the language puts the weekday first ("Sunday, November 29"). Else the whole date in one part. */
export function dayParts(iso: string, locale?: string): [string, string] {
  const [first, sep, ...rest] = new Intl.DateTimeFormat(locale, { weekday: 'long', month: 'long', day: 'numeric' }).formatToParts(new Date(iso))
  const all = [first, sep, ...rest].map((p) => p.value).join('')
  return first.type === 'weekday' && /^,?\s*$/.test(sep.value) ? [first.value, all.slice((first.value + sep.value).length)] : ['', all]
}

function DateBox({ iso }: { iso: string }) {
  const [weekday, date] = dayParts(iso)
  return <>{weekday && <span className="wd">{weekday}</span>} <span className="md">{date}</span></>
}

/** The screen space left while a phone keyboard is open, or null. Phones cover the page with the keyboard instead of resizing it. */
function useKeyboard() {
  const [box, setBox] = useState<{ height: number; top: number } | null>(null)
  useEffect(() => {
    const vv = window.visualViewport
    if (!vv) return
    const read = () => setBox(vv.scale < 1.05 && document.documentElement.clientHeight - vv.height > 150 ? { height: vv.height, top: vv.offsetTop } : null)
    read()
    vv.addEventListener('resize', read); vv.addEventListener('scroll', read)
    return () => { vv.removeEventListener('resize', read); vv.removeEventListener('scroll', read) }
  }, [])
  return box
}

export interface Session { id: string; concept_id: string; name: string }
type Stage = { s: 'teach' } | { s: 'grade' } | { s: 'report'; r: Report; mine: Record<string, SelfRating> }

/** Teach, then Self-grade, then Report. No main menu while this runs. */
export function TeachFlow({ session, onExit, onReport }: { session: Session; onExit: () => void; onReport?: () => void }) {
  const [stage, setStage] = useState<Stage>({ s: 'teach' })
  const [points, setPoints] = useState<string[]>([])
  if (stage.s === 'teach') return <Teach {...session} points={points} onSent={(t) => setPoints((p) => [...p, t])} onFinish={() => setStage({ s: 'grade' })} />
  if (stage.s === 'grade') return <Grade {...session} points={points} onDone={(r, mine) => { onReport?.(); setStage({ s: 'report', r, mine }) }} />
  return <ReportView r={stage.r} id={session.id} mine={stage.mine} onAgain={onExit} />
}

type Turn = { me: string; q: string }

function Teach({ id, name, points, onSent, onFinish }: Session & { points: string[]; onSent: (t: string) => void; onFinish: () => void }) {
  const [text, setText] = useState('')
  const [past, setPast] = useState<Turn[]>([])
  const [now, setNow] = useState<Turn | null>(null) // the turn the AI student is answering
  const [err, setErr] = useState('')
  const [secs, setSecs] = useState(0)
  const [waking, setWaking] = useState(false)
  const end = useRef<HTMLLIElement>(null)
  useEffect(() => { const t = setInterval(() => setSecs((n) => n + 1), 1000); return () => clearInterval(t) }, [])
  const kb = useKeyboard()
  // Under 220 px only happens with the phone held sideways: question and writing box then sit side by side.
  const fit = !kb ? '' : kb.height < 220 ? ' kb flat' : kb.height < 340 ? ' kb tight' : ' kb'
  useEffect(() => { end.current?.scrollIntoView?.({ block: fit ? 'start' : 'nearest' }) }, [past.length, now?.q, kb?.height])
  const send = async () => {
    const t = text.trim()
    if (!t || now) return
    setErr(''); setText(''); setNow({ me: t, q: '' })
    let q = ''
    let failed = false
    try {
      await sendTurn(id, t, (e) => {
        if (e.event === 'token') { q += e.data.text; setNow({ me: t, q }) }
        if (e.event === 'error') failed = true
      }, () => setWaking(true))
    } catch { failed = true }
    setNow(null); setWaking(false)
    if (failed) {
      setErr('The AI student could not answer just now. Your words are kept. Press Send to try again.')
      setText((cur) => cur || t) // back in the box, unless the student already typed something new
    } else { setPast((p) => [...p, { me: t, q }]); onSent(t) }
  }
  // Sideways there is no room above the box: a send error goes with the question, which scrolls.
  const flat = fit.endsWith('flat')
  const alert = err && <div className="error" role="alert">{err}</div>
  const turns = now ? [...past, now] : past
  const last = turns[turns.length - 1]
  const mine = (t: Turn, key: string) => <li key={key} className="me"><span className="sr">You said: </span><Math text={t.me} /></li>
  return (
    <div className={'teachview' + fit} style={kb ?? undefined}>
      <header className="teachbar">
        <h1>{name}</h1>
        <small role="timer" aria-label="Time spent">{fmtTime(secs)}</small>
        <button className="plain" disabled={!!now || points.length === 0} onClick={onFinish}>Finish</button>
      </header>
      <div className="talk">
        <p className="rules">The AI student only asks questions. It never corrects or teaches. Course notes are hidden until you finish.</p>
        <ol className="thread">
          {turns.slice(0, -1).flatMap((t, i) => [
            mine(t, `m${i}`),
            <li key={`q${i}`} className="question"><Face /><div className="say"><span className="who">AI student</span><Math text={t.q} /></div></li>,
          ])}
          {last && mine(last, `m${turns.length - 1}`)}
          {/* The newest question stays in this one element, so a screen reader hears only what is new. */}
          <li key="live" ref={end} className={last ? 'question live' : 'question live hint'} aria-live="polite">
            <Face />
            <div className={last && last.q.length > 110 ? 'say long' : 'say'}>
              {flat && alert}
              {last && <span className="who">AI student</span>}
              {waking && !last?.q ? 'Waking up the server. This can take a minute. Your words are kept.'
                : now && !now.q ? 'Thinking...'
                : last ? <Math text={last.q} />
                : 'Start by explaining the topic. Put formulas between dollar signs. Press Finish when you are done, to check your explanation.'}
            </div>
          </li>
        </ol>
      </div>
      <div className="composer">
        {!flat && alert}
        <label htmlFor="ed">Your explanation</label>
        <div className="box">
          <div className={text ? 'preview' : 'preview empty'} aria-label="Preview">{text ? <Math text={text} /> : 'Your formulas appear here as you type.'}</div>
          <textarea id="ed" autoFocus value={text} onChange={(e) => setText(e.target.value)} placeholder="The tail is $P(T>t)=e^{-at}$." />
          <div className="foot">
            <small>Formulas go between dollar signs, like $x^2$.</small>
            <button disabled={!!now || !text.trim()} onClick={send}>Send</button>
          </div>
        </div>
      </div>
    </div>
  )
}

/** Self-grade per key idea of the topic. Saved, but changes no review date. */
function Grade({ id, concept_id, points, onDone }: Session & { points: string[]; onDone: (r: Report, mine: Record<string, SelfRating>) => void }) {
  const [claims, setClaims] = useState<Claim[] | null>(null)
  const [on, setOn] = useState<Record<string, SelfRating>>({})
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  useEffect(() => { listClaims(concept_id).then(setClaims, () => setClaims([])) }, [concept_id])
  // With no key ideas to grade, fall back to the points the student sent; those are not saved.
  const rows = claims?.length ? claims.map((c) => ({ key: c.id, text: c.text })) : points.map((p, i) => ({ key: `p${i}`, text: p }))
  const go = async () => {
    setBusy(true); setErr('')
    const grades = (claims ?? []).filter((c) => on[c.id]).map((c) => ({ claim_id: c.id, rating: on[c.id] }))
    if (grades.length) await saveSelfGrades(id, grades).catch(() => {}) // a lost guess must not block the check
    try { onDone(await finish(id), on) }
    catch { setErr('We could not check your explanation. Nothing was lost. Please try again.'); setBusy(false) }
  }
  if (claims === null) return <p className="loading">Loading...</p>
  return (
    <>
      <h1>How do you feel about this concept?</h1>
      <p className="sub">For each point, say whether you think you got it right, are not sure, or got it wrong. Only for you. Your review dates do not change.</p>
      <ul className="rows">
        {rows.map((row, i) => (
          <li key={row.key}>
            <fieldset className="seg">
              <legend><small>Point {i + 1}</small><span><Math text={row.text} /></span></legend>
              <div className="opts">
                {RATINGS.map(([v, w]) => (
                  <label key={v}>
                    <input type="radio" name={row.key} checked={on[row.key] === v} onChange={() => setOn({ ...on, [row.key]: v })} />
                    {w}
                  </label>
                ))}
              </div>
            </fieldset>
          </li>
        ))}
      </ul>
      <div className="dock">
        {err && <div className="error" role="alert">{err}</div>}
        <button disabled={busy} onClick={go}>{busy ? 'Checking...' : 'Show my results'}</button>
      </div>
    </>
  )
}

/** The short reason under the date: the server's words if it sends any, else counted from the labels. */
export function reasonLine(r: Report): string {
  const said = r.schedule?.payload?.reason
  if (typeof said === 'string' && said) return said
  const n = r.results.length
  const gaps = r.results.filter((c) => c.label !== 'supported').length
  if (!n) return ''
  return gaps ? `${gaps} of ${n} points were not right or missing.` : n === 1 ? 'The point matched the course notes.' : `All ${n} points matched the course notes.`
}

function ReportView({ r: first, id, mine, onAgain }: { r: Report; id: string; mine: Record<string, SelfRating>; onAgain: () => void }) {
  const [r, setR] = useState(first)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const retry = async () => {
    setBusy(true); setErr('')
    try { setR(await finish(id)) } catch { setErr('The check is still not working. Your explanation is saved. Please try again later.') }
    setBusy(false)
  }
  const unchecked = r.status === 'unchecked'
  const right = Object.values(mine).filter((g) => g === 'right').length
  const found = r.results.filter((c) => c.label === 'supported').length
  const before = r.schedule && new Date(r.schedule.due_before).getFullYear() > 2000 ? r.schedule.due_before : null
  return (
    <>
      <h1>Your results</h1>
      {unchecked ? (
        <div className="banner" role="status">
          <strong>Not checked yet.</strong> Nothing changed: your review date stays the same and your explanation is saved.
          <div className="row"><button disabled={busy} onClick={retry}>{busy ? 'Trying...' : 'Try the check again'}</button>
            <button className="text" onClick={onAgain}>Try later</button></div>
        </div>
      ) : r.schedule && (
        <div className="outcome" role="status">
          <small>Next review:</small>
          {before && <s><span className="sr">Was </span>{day(before)}</s>}
          <strong>{before && <span className="sr">Now </span>}<DateBox iso={r.schedule.due_after} /></strong>
          <p>{reasonLine(r)}</p>
        </div>
      )}
      {err && <div className="error" role="alert">{err}</div>}
      <p className="guess">Your guess: you marked {right} {right === 1 ? 'point' : 'points'} as right.{!unchecked && <> The check found {found} correct.</>}</p>
      <ul className="rows">
        {r.results.map((c, i) => (
          <li key={i} className="result">
            <div className="row">
              {unchecked ? <span className="label absent">Not checked</span> : <span className={`label ${c.label}`}>{WORDS[c.label]}</span>}
              {c.claim_id && mine[c.claim_id] && <small>Your guess: {RATING_WORD[mine[c.claim_id]]}</small>}
            </div>
            <div className="body">
              {c.student_text ? <p><small>You said </small><Math text={c.student_text} /></p> : <p>You did not mention this idea.</p>}
              {!unchecked && c.correction && <p className="corr"><small>Correction </small><Math text={c.correction} /></p>}
              {!unchecked && c.citation && <blockquote>&ldquo;{c.citation.quote}&rdquo; <small>{c.citation.locator}</small></blockquote>}
              {!unchecked && <Dispute id={id} claim={c.claim_id} />}
            </div>
          </li>
        ))}
      </ul>
      {!unchecked && <div className="end"><button onClick={onAgain}>Back to Today</button></div>}
    </>
  )
}

function Dispute({ id, claim }: { id: string; claim: string | null }) {
  const [open, setOpen] = useState(false)
  const [note, setNote] = useState('')
  const [state, setState] = useState<'' | 'busy' | 'sent' | 'failed'>('')
  if (state === 'sent') return <p className="note" role="status">Thanks. A person will read this. Your review date stays as shown.</p>
  if (!open) return <button className="text" onClick={() => setOpen(true)}>I think this check is wrong</button>
  const send = async () => {
    setState('busy')
    try { await dispute(id, claim, note.trim()); setState('sent') } catch { setState('failed') }
  }
  return (
    <div className="dispute">
      <label>What looks wrong? (you can leave this empty)
        <textarea className="short" value={note} onChange={(e) => setNote(e.target.value)} /></label>
      {state === 'failed' && <div className="error" role="alert">We could not send this. Please try again.</div>}
      <div className="row">
        <button disabled={state === 'busy'} onClick={send}>Send to a person</button>
        <button className="text" onClick={() => setOpen(false)}>Cancel</button>
      </div>
    </div>
  )
}
