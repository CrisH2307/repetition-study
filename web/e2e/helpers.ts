import { APIRequestContext } from '@playwright/test'

/** Give a topic one required key idea, quoting the first block the mock holds. */
export async function addKeyIdea(request: APIRequestContext, concept: string) {
  const course = (await (await request.get('/v1/courses')).json())[0].id
  const b = (await (await request.get(`/v1/courses/${course}/blocks`)).json())[0]
  await request.post(`/v1/concepts/${concept}/claims`, { data: { text: 'A key idea', kind: 'statement', required: true, anchor: { block_id: b.id, quote: b.text_md.slice(0, 10) } } })
}
