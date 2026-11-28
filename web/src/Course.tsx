import { FormEvent, MouseEvent, ReactNode, useEffect, useState } from 'react'
import { Math } from './Math'
import { WORDS } from './Teach'
import { Start, StartButton } from './App'
import { ShareBox } from './Share'
import {
  ClaimKind, CourseView, ImportJob, Page, SourceBlock, StudyCard, Subject, Upload,
  addClaim, addConcept, addCourse, courseView, getImport, getPage, importCsv, getUpload, listBlocks, listCourses, listPages, markReady, savePage, uploadNotes,
} from './api'

const msg = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong. Please try again.')
const pct = (n: number | null, none: string) => (n === null ? none : `${(n * 100).toFixed(0)}%`)
const STATUS: Record<Upload['status'], string> = { reading: 'Reading the file...', needs_checking: 'Pages need checking', ready: 'Ready' }

export function Courses() {
  const [list, setList] = useState<Subject[] | null>(null)
  const [name, setName] = useState('')
  const [h, setH] = useState('3')
  const [err, setErr] = useState('')
  const load = () => listCourses().then(setList, (e) => setErr(msg(e)))
  useEffect(() => { load() }, [])
  const add = async (e: FormEvent) => {
    e.preventDefault(); setErr('')
    try { await addCourse(name.trim(), Number(h) || 0); setName(''); load() } catch (e) { setErr(msg(e)) }
  }
  return (
    <>
      <h1>Courses</h1>
      {err && <div className="error" role="alert">{err}</div>}
      {list?.length === 0 && <p>No courses yet. Add your first one below.</p>}
      {!!list?.length && <ul className="rows">{list.map((c) => <li key={c.id} className="topic"><div><a href={`#/course/${c.id}`}><strong>{c.name}</strong></a><div><small>{c.weekly_hours} h a week</small></div></div></li>)}</ul>}
      <form className="card" onSubmit={add}>
        <h2>Add a course</h2>
        <label>Course name <input value={name} onChange={(e) => setName(e.target.value)} required /></label>
        <label>Hours a week <input type="number" min="0" step="0.5" value={h} onChange={(e) => setH(e.target.value)} /></label>
        <button disabled={!name.trim()}>Add course</button>
      </form>
    </>
  )
}

export function Course({ id, start }: { id: string; start: Start }) {
  const [v, setV] = useState<CourseView | null>(null)
  const [err, setErr] = useState('')
  const load = () => courseView(id).then(setV, (e) => setErr(msg(e)))
  useEffect(() => { load() }, [id])
  // ponytail: re-reads the whole course view while a file is being read; poll /uploads/{id} if this gets heavy.
  const reading = v?.notes.some((n) => n.status === 'reading')
  useEffect(() => { if (reading) { const t = setTimeout(load, 1500); return () => clearTimeout(t) } }, [v])
  if (err && !v) return <div className="error" role="alert">{err}</div>
  if (!v) return <p className="loading">Loading...</p>
  const names = Object.fromEntries(v.cards.map((c) => [c.concept_id, c.name]))
  const jump = (to: string) => (e: MouseEvent) => { e.preventDefault(); document.getElementById(to)?.scrollIntoView() }
  return (
    <>
      <h1>{v.course.name}</h1>
      <nav className="jump" aria-label="Sections of this course">
        {[['topics', 'Topics'], ['notes', 'Notes'], ['mistakes', 'Mistakes']].map(([k, w]) => <a key={k} href={`#${k}`} onClick={jump(`${k}-h`)}>{w}</a>)}
      </nav>
      <section className="cs">
        <h2 id="topics-h">Topics</h2>
        {v.cards.length === 0 && <p>No topics yet. Add one below.</p>}
        {v.cards.length > 0 && <ul className="rows">{v.cards.map((c) => <Card key={c.concept_id} c={c} course={id} start={start} onChange={load} />)}</ul>}
        <AddTopic course={id} onDone={load} />
        <ImportForm course={id} onDone={load} />
        <ShareBox course={id} />
      </section>
      <section className="cs">
        <h2 id="notes-h">Notes</h2>
        <p className="note">Only ready notes are quoted in corrections.</p>
        {v.notes.length === 0 && <p>No notes yet. Add a PDF or paste text below.</p>}
        {v.notes.length > 0 && (
          <ul className="rows">
            {v.notes.map((n) => (
              <li key={n.id} className="topic">
                <div><strong>{n.filename}</strong>
                  <div><small>{STATUS[n.status]}{n.status !== 'reading' && `, ${n.pages_ready} of ${n.pages_total} pages ready`}</small></div>
                  {n.error && <div className="error" role="alert">{n.error}</div>}</div>
                {n.status !== 'reading' && n.pages_total > 0 && <a className="btn plain" href={`#/upload/${n.id}`}>Check pages</a>}
              </li>
            ))}
          </ul>
        )}
        <UploadForm course={id} onDone={load} />
      </section>
      <section className="cs">
        <h2 id="mistakes-h">Mistakes</h2>
        {v.mistakes.length === 0 ? <p><small>No mistakes found yet.</small></p> : (
          <ul className="rows">
            {v.mistakes.map((m, i) => (
              <li key={i} className="mistake">
                <div className="row"><strong>{names[m.concept_id] ?? ''}</strong><span className={`label ${m.label}`}>{WORDS[m.label]}</span></div>
                <div className="prose"><small>You said: </small>{m.student_text ? <Math text={m.student_text} /> : <small>Not mentioned</small>}</div>
                <blockquote>&ldquo;{m.quote}&rdquo;</blockquote>
                {m.page_id && <a href={`#/page/${m.page_id}`}>Page {m.page}</a>}
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  )
}

/** A rarely used form, folded away until it is wanted. */
const Fold = ({ title, children }: { title: string; children: ReactNode }) => <details className="fold"><summary>{title}</summary><div>{children}</div></details>

function UploadForm({ course, onDone }: { course: string; onDone: () => void }) {
  const [file, setFile] = useState<File | null>(null)
  const [text, setText] = useState('')
  const [title, setTitle] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const send = async (e: FormEvent) => {
    e.preventDefault(); setErr('')
    if (file && file.size > 20 * 1024 * 1024) return setErr('This file is bigger than 20 MB. Please split it and try again.')
    const f = new FormData()
    if (file) { f.append('filename', file.name); f.append('file', file) }
    else { f.append('filename', title.trim() || 'Pasted notes'); f.append('text', text) }
    setBusy(true)
    try { await uploadNotes(course, f); setFile(null); setText(''); setTitle(''); (e.target as HTMLFormElement).reset(); onDone() }
    catch (e) { setErr(msg(e)) }
    setBusy(false)
  }
  return (
    <Fold title="Add notes"><form onSubmit={send}>
      <label>A PDF file (up to 20 MB) <input type="file" accept="application/pdf" onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></label>
      <p><small>Or paste your notes as text:</small></p>
      <label>Title <input value={title} onChange={(e) => setTitle(e.target.value)} disabled={!!file} /></label>
      <label>Notes <textarea className="short" value={text} onChange={(e) => setText(e.target.value)} disabled={!!file} /></label>
      {err && <div className="error" role="alert">{err}</div>}
      <button disabled={busy || (!file && !text.trim())}>{busy ? 'Sending...' : 'Add notes'}</button>
    </form></Fold>
  )
}

function Card({ c, course, start, onChange }: { c: StudyCard; course: string; start: Start; onChange: () => void }) {
  return (
    <li className="topic">
      <div><strong>{c.name}</strong>
        <div><small>Recall: {pct(c.recall, 'no reviews yet')}. Explanation: {pct(c.explanation, 'not taught yet')}.</small></div>
        {c.next_due && <div><small>Next review {new Date(c.next_due).toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' })}</small></div>}</div>
      <StartButton id={c.concept_id} name={c.name} start={start} quiet />
      <details>
        <summary>Key ideas ({c.claims.length})</summary>
        <ul>{c.claims.map((k) => <li key={k.id}><Math text={k.text} /> <small>({k.locator}{k.required ? '' : ', optional'})</small></li>)}</ul>
        <AddClaim concept={c.concept_id} course={course} onDone={onChange} />
      </details>
    </li>
  )
}

const KINDS: [ClaimKind, string][] = [['definition', 'Definition'], ['statement', 'Statement'], ['condition', 'Condition'], ['method', 'Method']]

function AddClaim({ concept, course, onDone }: { concept: string; course: string; onDone: () => void }) {
  const [blocks, setBlocks] = useState<SourceBlock[] | null>(null)
  const [text, setText] = useState('')
  const [kind, setKind] = useState<ClaimKind>('statement')
  const [required, setRequired] = useState(true)
  const [block, setBlock] = useState('')
  const [quote, setQuote] = useState('')
  const [err, setErr] = useState('')
  useEffect(() => { listBlocks(course).then(setBlocks, () => setBlocks([])) }, [course])
  if (blocks === null) return null
  if (!blocks.length) return <p><small>To add a key idea, first check a page of your notes and mark it Ready.</small></p>
  const pick = (id: string) => { setBlock(id); setQuote(blocks.find((b) => b.id === id)?.text_md ?? '') }
  const send = async (e: FormEvent) => {
    e.preventDefault(); setErr('')
    try {
      await addClaim(concept, { text: text.trim(), kind, required, anchor: { block_id: block, quote } })
      setText(''); setBlock(''); setQuote(''); onDone()
    } catch (e) { setErr(msg(e)) }
  }
  const id = `c-${concept}`
  return (
    <form onSubmit={send} aria-label="Add a key idea">
      <h4>Add a key idea</h4>
      <label>The idea, in your words <textarea className="short" value={text} onChange={(e) => setText(e.target.value)} /></label>
      <div className="row">
        <label>Kind <select value={kind} onChange={(e) => setKind(e.target.value as ClaimKind)}>{KINDS.map(([k, w]) => <option key={k} value={k}>{w}</option>)}</select></label>
        <label className="check"><input type="checkbox" checked={required} onChange={(e) => setRequired(e.target.checked)} /> Must be explained</label>
      </div>
      <label htmlFor={`${id}-b`}>Where it is in your notes</label>
      <select id={`${id}-b`} value={block} onChange={(e) => pick(e.target.value)}>
        <option value="">Choose a passage</option>
        {blocks.map((b) => <option key={b.id} value={b.id}>{b.page ? `Page ${b.page}: ` : ''}{b.text_md.slice(0, 70)}</option>)}
      </select>
      <label>Exact words from that passage <textarea className="short" value={quote} onChange={(e) => setQuote(e.target.value)} /></label>
      <div className="note">Keep only the words that back up the idea. They must match the notes exactly.</div>
      {err && <div className="error" role="alert">{err}</div>}
      <button disabled={!text.trim() || !block || !quote.trim()}>Add key idea</button>
    </form>
  )
}

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

function ImportForm({ course, onDone }: { course: string; onDone: () => void }) {
  const [file, setFile] = useState<File | null>(null)
  const [job, setJob] = useState<ImportJob | null>(null)
  const [err, setErr] = useState('')
  const send = async (e: FormEvent) => {
    e.preventDefault(); setErr(''); setJob(null)
    const f = new FormData()
    f.append('file', file!)
    try {
      let j = await importCsv(course, f)
      setJob(j)
      while (j.status === 'running') { await wait(1000); setJob((j = await getImport(j.id))) }
      onDone()
    } catch (e) { setErr(msg(e)) }
  }
  const running = job?.status === 'running'
  return (
    <Fold title="Import from a CSV file"><form onSubmit={send} aria-label="Import from a CSV file">
      <p className="note">Columns: concept, claim, kind, quote. Each quote must be exact words from a Ready page.</p>
      <label>CSV file <input type="file" accept=".csv,text/csv" onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></label>
      {err && <div className="error" role="alert">{err}</div>}
      <button disabled={!file || running}>{running ? 'Importing...' : 'Import'}</button>
      {job && !running && (
        <div role="status">
          <p>{job.status === 'failed' ? 'The import failed. Check the file and try again. ' : ''}{job.rows_imported} of {job.rows_total} rows imported.</p>
          {job.row_errors.length > 0 && <ul>{job.row_errors.map((r) => <li key={r.row}>Line {r.row}: {r.error}</li>)}</ul>}
        </div>
      )}
    </form></Fold>
  )
}

function AddTopic({ course, onDone }: { course: string; onDone: () => void }) {
  const [name, setName] = useState('')
  const [err, setErr] = useState('')
  const send = async (e: FormEvent) => {
    e.preventDefault(); setErr('')
    try { await addConcept(course, name.trim()); setName(''); onDone() } catch (e) { setErr(msg(e)) }
  }
  return (
    <Fold title="New topic"><form className="row" onSubmit={send} aria-label="Add a topic">
      <label>Topic name <input value={name} onChange={(e) => setName(e.target.value)} /></label>
      <button disabled={!name.trim()}>Add topic</button>
      {err && <div className="error" role="alert">{err}</div>}
    </form></Fold>
  )
}

/** Page check: the page picture next to the text we read, so the student can fix it and mark it Ready. */
export function PageCheck({ uploadId, pageId }: { uploadId?: string; pageId?: string }) {
  const [up, setUp] = useState<Upload | null>(null)
  const [pages, setPages] = useState<Page[]>([])
  const [at, setAt] = useState(0)
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  useEffect(() => {
    (async () => {
      const uid = uploadId ?? (await getPage(pageId!)).upload_id
      const [u, ps] = await Promise.all([getUpload(uid), listPages(uid)])
      const i = pageId ? ps.findIndex((p) => p.id === pageId) : ps.findIndex((p) => p.status !== 'ready')
      setUp(u); setPages(ps); setAt(i < 0 ? 0 : i); setText(ps[i < 0 ? 0 : i]?.edited_text ?? '')
    })().catch((e) => setErr(msg(e)))
  }, [uploadId, pageId])
  if (err && !up) return <div className="error" role="alert">{err}</div>
  if (!up) return <p className="loading">Loading...</p>
  const p = pages[at]
  const go = (i: number) => { setAt(i); setText(pages[i].edited_text); setErr('') }
  const act = async (ready: boolean) => {
    setBusy(true); setErr('')
    try {
      let np = p
      if (text !== p.edited_text) np = await savePage(p.id, text)
      if (ready !== (np.status === 'ready')) np = await markReady(p.id, ready)
      setPages(pages.map((x) => (x.id === np.id ? np : x)))
    } catch (e) { setErr(msg(e)) }
    setBusy(false)
  }
  return (
    <>
      <p><a href={`#/course/${up.subject_id}`}>Back to the course</a></p>
      <h1>{up.filename}</h1>
      <p>Check that the text matches the page. Fix anything that is wrong, then mark the page Ready.</p>
      <nav className="row pages" aria-label="Pages">
        {pages.map((x, i) => (
          <button key={x.id} className="plain pg" aria-current={i === at || undefined} onClick={() => go(i)}>
            Page {x.number}{x.status === 'ready' ? ' ✓' : ''}
          </button>
        ))}
      </nav>
      {p && (
        <div className="pagecheck">
          <div className="card sheet">
            {p.has_image ? <img src={`/v1/pages/${p.id}/image`} alt={`Page ${p.number} of the file`} /> : <small>No picture for this page. It came from pasted text.</small>}
          </div>
          <div>
            <p><strong>Page {p.number}: {p.status === 'ready' ? 'Ready' : 'Needs checking'}</strong></p>
            <label htmlFor="pt">Text we read from the page</label>
            <textarea id="pt" value={text} readOnly={p.status === 'ready'} onChange={(e) => setText(e.target.value)} />
            {p.status === 'ready' && <div className="note">To change a Ready page, mark it as needing checks first.</div>}
            <div className="card preview prose" aria-label="Preview"><Math text={text} /></div>
            {err && <div className="error" role="alert">{err}</div>}
            <div className="row">
              {p.status === 'ready'
                ? <button className="plain" disabled={busy} onClick={() => act(false)}>Needs checking again</button>
                : <button disabled={busy} onClick={() => act(true)}>Mark Ready</button>}
            </div>
          </div>
        </div>
      )}
    </>
  )
}
