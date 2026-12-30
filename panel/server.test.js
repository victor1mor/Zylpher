import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { once } from 'node:events'
import { readFileSync } from 'node:fs'
import { createServer } from 'node:http'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { createPanel } from './server.js'

async function listen(t, server) {
  server.listen(0, '127.0.0.1')
  t.after(() => server.close())
  await once(server, 'listening')
  return '127.0.0.1:' + server.address().port
}

test('denied system notifications still watch the tab and stop when unchecked', async () => {
  const watch = Object.assign(new EventTarget(), { dataset: { stamp: '1', alerts: '0', url: '/activity' } })
  const notify = Object.assign(new EventTarget(), { checked: true })
  const elements = { watch, notify, 'only-alerts': new EventTarget(), activity: {}, permission: {} }
  const document = { title: 'Caixa de entrada', querySelector: selector => elements[selector.slice(1)] }
  const requests = []
  let timer
  runInNewContext(readFileSync(new URL('./inbox.js', import.meta.url), 'utf8'), {
    document, window: new EventTarget(), AbortSignal,
    Notification: { requestPermission: async () => 'denied' },
    fetch: async url => { requests.push(url); return Response.json(2) },
    setTimeout: (_, delay) => timer = delay, clearTimeout: () => { timer = undefined },
  })
  notify.dispatchEvent(new Event('change'))
  await new Promise(resolve => setImmediate(resolve))
  assert.equal(notify.checked, false)
  assert.equal(watch.checked, true)
  assert.deepEqual(requests, ['/activity'])
  assert.match(elements.permission.textContent, /indisponíveis/)
  assert.match(elements.activity.textContent, /atividade nova/)
  assert.equal(document.title, 'Nova atividade | Zylpher')
  assert.equal(timer, 30000)
  watch.checked = false
  watch.dispatchEvent(new Event('change'))
  assert.equal(timer, undefined)
  assert.equal(document.title, 'Caixa de entrada')
  assert.equal(elements.permission.textContent, '')
})

test('panel authenticates reads and session commands, keeping partial failures visible', async t => {
  let sessions = [{ name: 'loja', status: 'WORKING', updated_at: '2026-12-28T12:00:00Z' }]
  let qr = { session: 'loja', code: 'synthetic-pairing-value' }
  let qrReads = 0
  const commands = []
  let commandStatus = 200
  let metrics = '# HELP zylpher_webhook_pending Events\nzylpher_webhook_pending 7\n' +
    'zylpher_webhook_oldest_pending_age_seconds 1.250\nzylpher_webhook_delivery_failures_total 2\n' +
    'zylpher_webhook_retries_total 1\n'
  const api = await listen(t, createServer((req, res) => {
    if (req.method === 'POST') {
      if (req.headers.authorization !== 'Bearer test-secret') return res.writeHead(401).end()
      commands.push(req.url)
      if (commandStatus === 307) return res.writeHead(307, { Location: '/sessions/loja/start' }).end()
      if (commandStatus === 'wrong session') return res.end(JSON.stringify({ name: 'outra', status: 'STOPPED' }))
      if (commandStatus !== 200) return res.writeHead(commandStatus).end('internal details')
      sessions[0].status = req.url.endsWith('/stop') ? 'STOPPED' : 'STARTING'
      return res.end(JSON.stringify(sessions[0]))
    }
    assert.equal(req.method, 'GET')
    assert.ok(['/sessions', '/metrics', '/sessions/loja/qr'].includes(req.url))
    if (req.headers.authorization !== 'Bearer test-secret') return res.writeHead(401).end()
    if (req.url === '/sessions') return res.end(JSON.stringify(sessions))
    if (req.url === '/sessions/loja/qr') {
      qrReads++
      if (!qr) return res.writeHead(404).end()
      return res.end(JSON.stringify(qr))
    }
    if (metrics === null) return res.writeHead(503).end('internal details')
    res.end(metrics)
  }))
  const url = 'http://' + await listen(t, createPanel(api))
  const headers = { Authorization: 'Basic ' + Buffer.from('zylpher:test-secret').toString('base64') }
  assert.equal((await fetch(url)).status, 401)
  assert.equal((await fetch(url, { headers: { Authorization: 'Basic ' + Buffer.from('zylpher:wrong').toString('base64') } })).status, 401)
  assert.equal((await fetch(url, { headers, method: 'POST' })).status, 403)
  assert.equal((await fetch(url + '/sessions', { headers })).status, 404)
  const response = await fetch(url, { headers })
  assert.equal(response.status, 200)
  assert.equal(response.headers.get('cache-control'), 'no-store')
  const html = await response.text()
  for (const value of ['loja', 'Conectada', 'Eventos pendentes', '>7<', '1,25 s', 'Atualizar'])
    assert.ok(html.includes(value), value)
  assert.doesNotMatch(html, /test-secret|Bearer /)
  assert.doesNotMatch(html, /Ver QR/)
  assert.ok(html.includes('action="/sessions/loja/stop"'))
  assert.doesNotMatch(html, /Somente leitura|\/loja\/start/)
  const post = (action, origin = url, auth = headers) => fetch(url + '/sessions/loja/' + action, {
    method: 'POST', redirect: 'manual', headers: { ...auth, Origin: origin },
  })
  assert.equal((await fetch(url + '/sessions/loja/stop', { headers })).status, 404)
  for (const origin of ['https://example.org', 'null', '']) assert.equal((await post('stop', origin)).status, 403)
  for (const path of ['logout', 'delete', 'start?test', 'stop/extra']) assert.equal((await post(path)).status, 403)
  assert.equal((await post('stop', url, {})).status, 401)
  assert.equal((await post('stop', url, { Authorization: 'Basic ' + Buffer.from('zylpher:wrong').toString('base64') })).status, 401)
  assert.deepEqual(commands, [])
  for (const action of ['stop', 'start']) {
    const result = await post(action)
    assert.equal(result.status, 303)
    assert.equal(result.headers.get('location'), '/')
    assert.equal(result.headers.get('cache-control'), 'no-store')
    const page = await (await fetch(url, { headers })).text()
    assert.ok(page.includes('action="/sessions/loja/' + (action === 'stop' ? 'start' : 'stop') + '"'))
    assert.ok(page.includes(action === 'stop' ? 'Parada' : 'Ver QR'))
  }
  for (commandStatus of [409, 502, 307, 'wrong session']) {
    const result = await post('stop')
    assert.equal(result.status, 303)
    const notice = await (await fetch(url + result.headers.get('location'), { headers })).text()
    assert.match(notice, commandStatus === 409 ? /estado da sessão mudou/ : /Não foi possível confirmar/)
    assert.doesNotMatch(notice, /internal details|test-secret/)
  }
  assert.deepEqual(commands, ['/sessions/loja/stop', '/sessions/loja/start', ...Array(4).fill('/sessions/loja/stop')])
  sessions[0].status = 'STARTING'
  const starting = await (await fetch(url, { headers })).text()
  assert.match(starting, /href="\/qr\/loja"/)
  assert.equal(qrReads, 0)
  const path = url + '/qr/loja'
  assert.equal((await fetch(path)).status, 401)
  assert.equal((await fetch(url + '/qr/a%2Fb', { headers })).status, 404)
  const pairing = await fetch(path, { headers })
  assert.equal(pairing.headers.get('cache-control'), 'no-store')
  const code = await pairing.text()
  assert.match(code, /aria-label="QR Code para vincular a sessão loja"/)
  assert.match(code, /class="qr-mod"/)
  assert.doesNotMatch(code, /synthetic-pairing-value|test-secret/)
  assert.equal(qrReads, 1)
  for (qr of [{ session: 'outra', code: 'wrong' }, { session: 'loja', code: 'a'.repeat(4096) }, null]) {
    const absent = await (await fetch(path, { headers })).text()
    assert.match(absent, /QR Code indisponível/)
    assert.doesNotMatch(absent, /class="qr-mod"/)
  }
  for (const asset of ['/aurea.css', '/dist/fonts.css', '/files/inter-variable-normal.woff2', '/aurea-icons.svg'])
    assert.equal((await fetch(url + asset)).status, 200, asset)
  sessions = []
  metrics = null
  const partial = await (await fetch(url, { headers })).text()
  assert.match(partial, /Nenhuma sessão cadastrada/)
  assert.match(partial, /Métricas da fila indisponíveis/)
  assert.doesNotMatch(partial, /internal details|Eventos pendentes/)
  sessions = [{ name: '<b>', status: 'STOPPED' }]
  metrics = 'zylpher_webhook_pending 0\n'
  const incomplete = await (await fetch(url, { headers })).text()
  assert.match(incomplete, /&lt;b&gt;/)
  assert.doesNotMatch(incomplete, /<form/)
  assert.match(incomplete, /Métricas da fila indisponíveis/)
  assert.throws(() => createPanel('example.invalid:7360'))
})

test('session lifecycle, destination queues and conversations use only the selected session', async t => {
  const target = { name: 'loja', status: 'STOPPED', created_at: '2026-12-29T12:00:00Z', updated_at: '2026-12-29T12:00:01Z' }
  const jid = '1001@lid'
  const writes = []
  const attempts = []
  let legacy = false
  const session = '/sessions/loja'
  const api = await listen(t, createServer(async (req, res) => {
    if (req.headers.authorization !== 'Bearer local-test') return res.writeHead(401).end()
    const url = new URL(req.url, 'http://127.0.0.1')
    const data = payload => res.end(JSON.stringify(payload))
    if (req.method === 'GET') {
      if (req.url === '/sessions') return data([target])
      if (req.url === session) return data(target)
      if (req.url === '/metrics') return res.end(['pending', 'oldest_pending_age_seconds', 'delivery_failures_total', 'retries_total']
        .flatMap((k, i) => ['zylpher_webhook_' + k + ' 0', 'zylpher_destination_' + k + '{destination="socket.io"} ' + (17 + i)]).join('\n'))
      if (req.url === session + '/contacts') return data([{ jid, name: '<script>contato' }])
      if (req.url === session + '/chats') return data([{ jid, last_message_at: target.updated_at }])
      if (req.url === session + '/chats/' + jid + '/messages')
        return data({ items: [
          { from: jid, timestamp: target.updated_at, text: 'oi <img>' },
          { from_me: true, edited: true, timestamp: target.updated_at, text: 'minha resposta' },
          { from: jid, kind: 'image', timestamp: target.updated_at, text: '' },
          { from: jid, kind: 'poll', timestamp: target.updated_at },
        ], next_cursor: 'abc' })
      if (req.url === session + '/chats/' + jid + '/messages?cursor=abc') return data({ items: [] })
      if (req.url === session + '/media/local') return res.writeHead(200, { 'Content-Type': 'text/html' }).end('bytes')
    } else {
      const body = Buffer.from(await new Response(req).arrayBuffer()).toString()
      if (url.pathname.includes('/messages/')) {
        assert.match(url.pathname, /\/messages\/(text|media)\/conditional$/)
        attempts.push(req.headers['if-match'])
        if (legacy) return res.writeHead(404).end()
        if (req.headers['if-match'] !== '"' + target.updated_at + '"') return res.writeHead(412).end()
      }
      writes.push([req.method, url.pathname])
      if (req.url === '/sessions') {
        assert.deepEqual(JSON.parse(body), { name: 'loja' })
        return data(target)
      }
      if (req.method === 'DELETE' && req.url === session) return res.writeHead(204).end()
      if (req.url === session + '/logout') return data(target)
      if (req.url === session + '/messages/text/conditional') {
        assert.deepEqual(JSON.parse(body), { to: jid, text: 'texto privado' })
      } else if (url.pathname === session + '/messages/media/conditional') {
        assert.equal(req.headers['content-type'], 'text/plain')
        assert.equal(body, 'conteudo privado')
        assert.deepEqual(Object.fromEntries(url.searchParams), { to: jid, kind: 'document', caption: 'A & B', file_name: 'teste.txt' })
      } else assert.fail(req.url)
      return data({ session: 'loja', id: 'item', to: jid, status: 'sent' })
    }
    return res.writeHead(404).end()
  }))
  const url = 'http://' + await listen(t, createPanel(api))
  const headers = { Authorization: 'Basic ' + Buffer.from('zylpher:local-test').toString('base64') }
  const get = path => fetch(url + path, { headers })
  const page = async path => {
    const response = await get(path)
    assert.equal(response.status, 200)
    const html = await response.text()
    assert.doesNotMatch(html, /local-test|Bearer |texto privado|conteudo privado/)
    return html
  }
  const post = (path, fields, Origin = url) => fetch(url + path, {
    method: 'POST', redirect: 'manual', headers: { ...headers, Origin },
    body: fields instanceof FormData ? fields : new URLSearchParams(fields),
  })
  const submit = async (path, fields, location) => {
    const response = await post(path, fields)
    assert.equal(response.status, 303)
    assert.equal(response.headers.get('location'), location)
  }
  const html = await page('/')
  assert.match(html, /Destino socke<wbr\/?\s*>t.io/)
  for (const metric of [17, 18, 19, 20]) assert.ok(html.includes('>' + metric))
  assert.match(await page('/new'), /Criar sessão/)
  assert.equal((await post('/sessions', { name: 'loja' }, 'null')).status, 403)
  await submit('/sessions', { name: '../loja' }, '/?invalido')
  await submit('/sessions', { name: 'loja' }, '/?criada')
  assert.match(await page(session), /Desvincular aparelho/)
  const saved = target.created_at + '/' + target.updated_at
  for (const [action, confirm, location] of [
    ['logout', 'DESVINCULAR loja', '/?desvinculada'], ['delete', 'EXCLUIR loja', '/?excluida'],
  ]) {
    assert.ok((await page(session + '/' + action)).includes(saved))
    const path = session + '/confirm/' + action
    assert.equal((await post(path, { confirm, version: saved }, 'https://example.org')).status, 403)
    await submit(path, { confirm: 'EXCLUIR outra', version: saved }, '/?cancelado')
    await submit(path, { confirm, version: 'anterior' }, '/?cancelado')
    await submit(path, [['confirm', confirm], ['confirm', confirm], ['version', saved]], '/?cancelado')
    if (action === 'delete') {
      target.status = 'WORKING'
      await submit(path, { confirm, version: saved }, '/?cancelado')
      target.status = 'STOPPED'
    }
    await submit(path, { confirm, version: saved }, location)
  }
  assert.deepEqual(writes, [['POST', '/sessions'], ['POST', session + '/logout'], ['DELETE', session]])
  target.status = 'WORKING'
  assert.match(await page(session + '/chats'), /Caixa de entrada/)
  assert.match(await page(session + '/contacts'), /&lt;scri/)
  assert.equal(await (await get(session + '/activity')).json(), Date.parse(target.updated_at))
  const to = '?to=' + encodeURIComponent(jid)
  const chat = session + '/chat' + to
  const old = target.updated_at
  const opened = await page(chat)
  assert.match(opened, /Próxima página/)
  for (const part of ['Você em', '(editada)', 'minha resposta', '>Imagem<', '>Enquete<', 'oi &lt;img&gt;']) assert.ok(opened.includes(part), part)
  const sends = [...opened.matchAll(/<form [^>]*action="\/sessions\/loja\/(?:text|media)\?[^>]*>.*?<\/form>/gs)]
  assert.equal(sends.length, 2)
  for (const [form] of sends) {
    assert.equal((form.match(/name="updated_at"/g) ?? []).length, 1)
    assert.ok(form.includes('value="' + old + '"'))
  }
  assert.match(await page(chat + '&cursor=abc'), /Nenhuma mensagem/)
  assert.equal((await post(session + '/text' + to, { text: 'teste' }, 'null')).status, 403)
  await submit(session + '/text?to=..%2Fabc', { text: 'teste' }, '/?invalido')
  await submit(session + '/text' + to, { text: ' ' }, chat + '&notice=invalid')
  const text = { text: 'texto privado' }
  const changed = chat + '&notice=changed'
  await submit(session + '/text' + to, text, changed)
  await submit(session + '/text' + to, { ...text, updated_at: '*' }, changed)
  target.updated_at = '2026-12-29T12:00:01.000000001Z'
  await submit(session + '/text' + to, { ...text, updated_at: old }, changed)
  const form = new FormData()
  form.set('kind', 'document')
  form.set('file', new File(['conteudo privado'], 'teste.txt', { type: 'text/plain' }))
  form.set('caption', 'A & B')
  form.set('updated_at', old)
  await submit(session + '/media' + to, form, changed)
  assert.deepEqual(attempts, ['"' + old + '"', '"' + old + '"'])
  const blocked = await page(changed)
  assert.match(blocked, /Reabrir conversa/)
  assert.doesNotMatch(blocked, /name="updated_at"|minha resposta|Baixar página em JSON/)
  target.status = 'STOPPED'
  assert.doesNotMatch(await page(chat), /name="updated_at"/)
  target.status = 'WORKING'
  assert.ok((await page(chat)).includes('value="' + target.updated_at + '"'))
  text.updated_at = target.updated_at
  form.set('updated_at', target.updated_at)
  legacy = true
  for (const [action, fields] of [['text', text], ['media', form]])
    await submit(session + '/' + action + to, fields, chat + '&notice=unavailable')
  assert.equal(writes.length, 3)
  legacy = false
  await submit(session + '/text' + to, text, chat + '&notice=sent')
  await submit(session + '/media' + to, form, chat + '&notice=sent')
  assert.deepEqual(attempts.slice(2), Array(4).fill('"' + target.updated_at + '"'))
  assert.match(await page(chat + '&notice=sent'), /confirmou o envio/)
  assert.equal(writes.length, 5)
  const file = await get(session + '/file?id=local')
  assert.equal(file.headers.get('content-type'), 'application/octet-stream')
  assert.match(file.headers.get('content-disposition'), /^attachment/)
  assert.equal(await file.text(), 'bytes')
})

test('history search, local preferences, pagination and verified downloads preserve their session', async t => {
  const root = '/sessions/demo'
  const jid = '1001@lid'
  const target = { name: 'demo', status: 'WORKING', created_at: '2026-12-27T00:00:00Z', updated_at: '2026-12-28T07:32:11.373629Z' }
  const stamp = target.updated_at
  const sha = createHash('sha256').update('abc').digest('hex')
  const messages = root + '/chats/' + jid + '/messages'
  const changes = []
  let stored = 'abc'
  let pageReads = 0
  let changeDuringRead = false
  const api = await listen(t, createServer(async (req, res) => {
    assert.equal(req.headers.authorization, 'Bearer simulated')
    const json = value => res.end(JSON.stringify(value))
    if (req.method === 'GET') {
      if (req.url === root) return json(target)
      if (req.url === root + '/contacts') return json([{ jid, name: 'Marília' }])
      if (req.url === root + '/chats') return json([
        { jid, last_message_at: stamp, local_favorite: true, local_lists: ['Meus <testes>'], local_unread_count: 2, local_alert: true },
        { jid: '22@g.us', last_message_at: '2026-12-29T10:00:00Z', muted: true },
      ])
      if (req.url === root + '/media/abc') return res.writeHead(200, {
        'Content-Length': 3, 'X-Zylpher-SHA256': sha,
      }).end(stored)
      if (req.url === messages + '?search=a%26b&local_pinned=true&cursor=c2') {
        pageReads++
        if (changeDuringRead) target.updated_at = '2026-12-28T07:32:11.373629001Z'
        return json({ items: [{ from: jid, text: 'Resultado antigo' }] })
      }
      if (req.url === messages + '?search=a%26b&local_pinned=true') return json({
        items: [
          { id: 'pin1', from: jid, timestamp: stamp, text: 'a&b', local_pinned: true },
          { id: 'file', from: jid, timestamp: stamp, kind: 'image', media_id: 'abc', media_sha256: sha },
          { from: jid, kind: 'video', media_id: 'ausente' },
        ], next_cursor: 'c2',
      })
    }
    if (req.method === 'POST') {
      if (req.headers['if-match'] !== '"' + target.updated_at + '"') return res.writeHead(412).end()
      if (req.url === root + '/chats/settings') {
        changes.push(await new Response(req).json())
        return res.writeHead(204).end()
      }
      if (req.url === root + '/chats/' + jid + '/history/request')
        return res.writeHead(202).end(JSON.stringify({ request_id: 'demo', status: 'requested', limit: 50 }))
    }
    assert.fail(req.url)
  }))
  const url = 'http://' + await listen(t, createPanel(api))
  const headers = { Authorization: 'Basic ' + Buffer.from('zylpher:simulated').toString('base64') }
  const query = '?to=1001%40lid&search=a%26b&local_pinned=true'
  const chat = root + '/chat' + query
  const get = path => fetch(url + path, { headers, redirect: 'manual' })
  const post = (action, params, Origin = url) => fetch(url + root + '/' + action + query, {
    method: 'POST', redirect: 'manual', headers: { Origin, ...headers },
    body: new URLSearchParams({ updated_at: stamp, ...params }),
  })
  const inbox = await (await get(root + '/chats')).text()
  assert.match(inbox, /data-tags="favorites unread alert"/)
  assert.match(inbox, /data-tags="groups muted"/)
  assert.match(inbox, /id="pinned"/)
  assert.match(inbox, /id="alert"/)
  assert.match(inbox, /id="clear-filter"/)
  assert.match(inbox, /2 não lidas/)
  assert.match(inbox, />Marília</)
  assert.match(inbox, /aria-label="Meus &lt;testes&gt;"/)
  assert.match(inbox, /Meus &lt;testes&gt;/)
  assert.equal(await (await get(root + '/activity/alerts')).json(), Date.parse(stamp))
  assert.equal(await (await get(root + '/activity')).json(), Date.parse('2026-12-29T10:00:00Z'))
  const first = await (await get(chat)).text()
  assert.match(first, /role="navigation" aria-label="Atalhos da conversa"/)
  assert.match(first, /id="history" tabindex="-1"/)
  assert.match(first, /<h2[^>]*id="preferences" tabindex="-1"/)
  assert.match(await (await get(chat + '&notice=saved')).text(), /id="notice" tabindex="-1"/)
  assert.match(first, /name="search" value="a&amp;b"/)
  assert.match(first, /search=a%26b&amp;local_pinned=true&amp;cursor=c2#history/)
  assert.match(first, /older\?to=1001%40lid&amp;search=a%26b&amp;local_pinned=true"/)
  assert.match(first, /Remover dos favoritos/)
  assert.match(first, /Desafixar/)
  assert.equal(first.split('/attachment?').length, 2)
  const last = await (await get(chat + '&cursor=c2')).text()
  assert.match(last, /Resultado antigo/)
  assert.match(last, /Primeira página/)
  assert.doesNotMatch(last, /Próxima página/)
  const legacy = chat + '&cursor=c2&download=true'
  assert.equal((await get(legacy)).headers.get('location'), '/?invalido')
  const downloadURL = last.match(/href="([^"]+&amp;download=true&amp;version=[^"]+)"/)[1].replaceAll('&amp;', '&')
  assert.equal(downloadURL, legacy + '&version=' + encodeURIComponent(target.created_at + '/' + stamp))
  const exported = await get(downloadURL)
  assert.match(exported.headers.get('content-disposition'), /historico.json/)
  assert.equal((await exported.json()).items[0].text, 'Resultado antigo')
  assert.equal(pageReads, 2)
  const refused = async path => {
    const result = await get(path)
    assert.equal(result.status, 303)
    assert.equal(result.headers.get('location'), '/?conflito')
    assert.equal(result.headers.get('content-disposition'), null)
    assert.equal(await result.text(), '')
  }
  const created = target.created_at
  target.created_at = '2026-12-27T01:00:00Z'
  await refused(downloadURL)
  target.created_at = created
  target.updated_at = '2026-12-28T07:32:11.373629001Z'
  await refused(downloadURL)
  target.updated_at = stamp
  assert.equal(pageReads, 2)
  changeDuringRead = true
  await refused(downloadURL)
  assert.equal(pageReads, 3)
  target.updated_at = stamp
  await refused(chat + '&cursor=c2')
  assert.equal(pageReads, 4)
  changeDuringRead = false
  target.updated_at = stamp
  for (const suffix of ['&version=extra', '&download=true', '&notice=saved'])
    assert.equal((await get(downloadURL + suffix)).headers.get('location'), '/?invalido')
  assert.equal((await get(legacy + '&version=')).headers.get('location'), '/?invalido')
  assert.equal((await get(chat + '&version=extra')).headers.get('location'), '/?invalido')
  assert.equal(pageReads, 4)
  for (const suffix of ['&search=outro', '&cursor=%2F', '&local_pinned=false', '&extra=true', '&search=%00']) {
    assert.equal((await get(chat + suffix)).headers.get('location'), '/?invalido')
  }
  const settings = { action: 'local_favorite', enabled: 'false' }
  assert.equal((await post('settings', settings, 'https://example.org')).status, 403)
  for (const data of [
    { ...settings, action: 'block' }, { ...settings, enabled: 'yes' }, { ...settings, id: 'a' },
    { ...settings, action: 'local_list', list: '  ' }, { ...settings, action: 'local_pin_message', id: 'a' },
  ]) assert.equal((await post('settings', data)).headers.get('location'), chat + '&notice=invalid')
  assert.equal(changes.length, 0)
  for (const data of [
    settings, { action: 'local_unread', enabled: 'true' }, { action: 'local_alert', enabled: 'false' },
    { action: 'local_list', enabled: 'true', list: 'Meus <testes>' },
    { action: 'local_pin_message', enabled: 'true', id: 'pin1', sender: jid },
  ]) {
    assert.equal((await post('settings', data)).headers.get('location'), chat + '&notice=saved')
    assert.deepEqual(changes.at(-1), { ...data, chat: jid, enabled: data.enabled === 'true' })
  }
  assert.equal((await post('older', {})).headers.get('location'), chat + '&notice=requested')
  const file = { id: 'abc', sha }
  const download = await post('attachment', file)
  assert.equal(download.headers.get('content-type'), 'application/octet-stream')
  assert.equal(await download.text(), 'abc')
  stored = 'xyz'
  assert.equal((await post('attachment', file)).headers.get('location'), chat + '&notice=missing')
  stored = 'abc'
  target.updated_at = '2026-12-29T09:00:00Z'
  for (const [action, params] of [['attachment', file], ['settings', settings], ['older', {}]]) {
    assert.equal((await post(action, params)).headers.get('location'), chat + '&notice=changed')
  }
  assert.equal(changes.length, 5)
})
