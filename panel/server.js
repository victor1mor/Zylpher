import { readFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { QRCode } from '@aurea-uds/react/qrcode'
import { creation, details, directory, conversation, chatID, chatURL, confirmation, version, sendBody, watchStamp, status, sessionName, date } from './sessions.js'
import {
  Alert, AureaProvider, Badge, Button, Cluster, Container, EmptyState, Grid,
  Heading, Icon, KPI, Section, Stack, Table, Text, ptBR,
} from '@aurea-uds/react'

const fonts = new URL(import.meta.resolve('@aurea-uds/fonts/css'))
const assets = new Map([
  ['/inbox.js', ['text/javascript', readFileSync(new URL('./inbox.js', import.meta.url))]],
  ['/dist/fonts.css', ['text/css', readFileSync(fonts)]],
  ['/aurea.css', ['text/css', readFileSync(new URL(import.meta.resolve('@aurea-uds/core/css')))]],
  ['/aurea-icons.svg', ['image/svg+xml', readFileSync(new URL(import.meta.resolve('@aurea-uds/icons/sprite')))]],
])
for (const [path] of assets.get('/dist/fonts.css')[1].toString().matchAll(/\/files\/[\w-]+\.woff2/g)) {
  assets.set(path, ['font/woff2', readFileSync(new URL('..' + path, fonts))])
}

function sessionsView(sessions) {
  if (!Array.isArray(sessions) || !sessions.every(s => s && typeof s.name === 'string' && status.has(s.status)))
    return h(Alert, { variant: 'warning', title: 'Não foi possível consultar as sessões.' })
  if (!sessions.length)
    return h(EmptyState, { icon: 'chats-circle', title: 'Nenhuma sessão cadastrada' })
  return h(Table, { fit: true, dividers: true, 'aria-label': 'Sessões do WhatsApp' },
    h('thead', null, h('tr', null, ['Nome e última alteração', 'Estado'].map(title =>
      h('th', { scope: 'col', key: title }, title)))),
    h('tbody', null, sessions.map(s => {
      const [label, variant] = status.get(s.status)
      const valid = /^[\w-]{1,64}$/.test(s.name)
      const start = s.status === 'STOPPED' || s.status === 'FAILED'
      const action = start ? 'Iniciar' : 'Parar'
      return h('tr', { key: s.name },
        h('th', { scope: 'row' }, h(Stack, { gap: '1' },
          h(Text, { weight: 'semibold' }, sessionName(s.name)),
          h(Text, { tone: 'muted', weight: 'normal' },
            Number.isFinite(Date.parse(s.updated_at)) ? date.format(new Date(s.updated_at)) : 'Sem data'),
          valid && h(Cluster, { gap: '2' },
            h(Button, { href: '/sessions/' + s.name, variant: 'outline', 'aria-label': 'Detalhes de ' + s.name }, 'Detalhes'),
            s.status === 'WORKING' && h(Button, { href: '/sessions/' + s.name + '/chats',
              'aria-label': 'Conversas de ' + s.name }, 'Conversas')))),
        h('td', null, h(Cluster, { gap: '3' },
          h(Badge, { variant, size: 'lg', dot: true }, label),
          valid && s.status === 'STARTING' &&
            h(Button, { href: '/qr/' + s.name, 'aria-label': 'Ver QR da sessão ' + s.name }, 'Ver QR'),
          valid && h('form', { method: 'post', action: '/sessions/' + s.name + (start ? '/start' : '/stop') },
            h(Button, { type: 'submit', variant: start ? 'primary' : 'outline',
              'aria-label': action + ' sessão ' + s.name }, action)))))
    })))
}

function queueView(metrics) {
  const values = new Map()
  const destinations = new Map()
  for (const line of (metrics ?? '').split('\n')) {
    const match = /^zylpher_webhook_(\w+) (\d+(?:\.\d+)?)$/.exec(line.trim())
    if (match) values.set(match[1], Number(match[2]))
    const dest = /^zylpher_destination_(\w+)\{destination="([\w.-]{1,64})"\} (\d+(?:\.\d+)?)$/.exec(line.trim())
    if (dest) {
      if (!destinations.has(dest[2])) destinations.set(dest[2], new Map())
      destinations.get(dest[2]).set(dest[1], Number(dest[3]))
    }
  }
  return h(Stack, { gap: '5' }, counters(values),
    Array.from(destinations, ([name, series]) => h(Stack, { key: name },
      h(Heading, { level: 3 }, 'Destino ', sessionName(name)), counters(series))),
    h(Text, { tone: 'muted' }, 'Falhas e novas tentativas são contadas desde o início do motor.'))
}

function counters(values) {
  const pending = values.get('pending')
  const oldest = values.get('oldest_pending_age_seconds')
  const failures = values.get('delivery_failures_total')
  const retries = values.get('retries_total')
  if (![pending, failures, retries].every(Number.isSafeInteger) || !Number.isFinite(oldest))
    return h(Alert, { variant: 'warning', title: 'Métricas da fila indisponíveis.' })
  return h(Grid, { min: 'sm' },
      h(KPI, { label: 'Eventos pendentes', value: pending, variant: 'brand' }),
      h(KPI, { label: 'Espera mais longa', value: oldest.toLocaleString('pt-BR') + ' s' }),
      h(KPI, { label: 'Falhas de entrega', value: failures }),
      h(KPI, { label: 'Novas tentativas', value: retries }))
}

function pairingView(name, data) {
  // The default QR label includes the pairing secret. Never render it as text.
  const available = data?.session === name && typeof data.code === 'string' &&
    data.code.trim().length > 0 && Buffer.byteLength(data.code) <= 1024
  return h(Stack, { align: 'center', gap: '5' },
    h(Heading, { level: 1, align: 'center' }, 'Vincular aparelho'),
    h(Text, { weight: 'semibold' }, 'Sessão ', sessionName(name)),
    available ? h(QRCode, { value: data.code, size: 'lg', label: 'QR Code para vincular a sessão ' + name })
      : h(Alert, { variant: 'warning', title: 'QR Code indisponível' },
        'A sessão pode já estar vinculada ou ainda não ter um código.'),
    available && h(Text, { align: 'center' }, 'Leia o código pelo WhatsApp no celular. Não compartilhe esta tela.'),
    h(Cluster, { justify: 'center' },
      h(Button, { href: '/qr/' + name, leadingIcon: 'arrows-clockwise', size: 'lg' }, 'Atualizar QR'),
      h(Button, { href: '/', variant: 'outline', size: 'lg' }, 'Voltar às sessões')))
}

function page(content, title) {
  return '<!doctype html>' + renderToStaticMarkup(
    h('html', { lang: 'pt-BR', 'data-density': 'spacious' },
      h('head', null,
        h('meta', { charSet: 'utf-8' }),
        h('meta', { name: 'viewport', content: 'width=device-width, initial-scale=1' }),
        h('title', null, title + ' | Zylpher'),
        h('script', { defer: true, src: '/inbox.js' }),
        h('link', { rel: 'stylesheet', href: '/dist/fonts.css' }),
        h('link', { rel: 'stylesheet', href: '/aurea.css' })),
      h('body', null, h(AureaProvider, { strings: ptBR, density: 'spacious' },
        h('main', null, h(Section, { spacing: 'sm' }, h(Container, { size: 'lg' },
          content)))))))
}

const notices = new Map([
  ['/?conflito', 'O estado da sessão mudou. Confira a lista antes de tentar novamente.'],
  ['/?falha', 'Não foi possível confirmar a operação. Atualize a lista antes de tentar novamente.'],
  ['/?invalido', 'Confira os campos. Nenhum comando foi enviado.'],
  ['/?cancelado', 'Confirmação incorreta ou sessão alterada. Nenhum comando foi enviado.'],
  ['/?criada', 'Sessão criada. Inicie a sessão para vincular um aparelho.'],
  ['/?desvinculada', 'Aparelho desvinculado. A sessão está parada.'],
  ['/?excluida', 'Sessão excluída.'],
])

function dashboard(sessions, metrics, notice) {
  return h(Stack, { gap: '8' },
    h(Cluster, { justify: 'between' },
      h(Cluster, null,
        h(Icon, { name: 'chats-circle', size: 'xl', weight: 'fill' }),
        h(Heading, { level: 1 }, 'Zylpher'),
        h(Badge, { size: 'lg' }, 'Painel local')),
      h(Cluster, null,
        h(Text, { tone: 'muted' }, 'Consulta em ' + date.format(new Date())),
        h(Button, { href: '/', leadingIcon: 'arrows-clockwise', size: 'lg' }, 'Atualizar'))),
    notice && h(Alert, { variant: notice.variant, title: notice.text }),
    h(Stack, null, h(Cluster, { justify: 'between' }, h(Heading, { level: 2 }, 'Sessões'),
      h(Button, { href: '/new', leadingIcon: 'plus' }, 'Nova sessão')), sessionsView(sessions)),
    h(Stack, null, h(Heading, { level: 2 }, 'Fila de webhooks'), queueView(metrics)))
}

// Only authenticated loopback forms use a fixed Content-Length. Cap the data
// before parsing multipart, and reject repeated fields instead of picking one.
async function readForm(req, media) {
  const type = req.headers['content-type'] ?? ''
  const limit = media ? 16 * 1024 ** 2 + 16384 : 65536
  if (type.split(';')[0] !== (media ? 'multipart/form-data' : 'application/x-www-form-urlencoded') ||
      !(Number(req.headers['content-length']) <= limit)) {
    req.resume()
    return null
  }
  const parts = []
  for await (const part of req) parts.push(part)
  const data = new Response(Buffer.concat(parts), { headers: { 'Content-Type': type } })
  const form = await data.formData()
  const fields = [...form.keys()]
  return fields.length === new Set(fields).size ? form : null
}

// Preserve the API's fractional seconds. A Date round trip would lose nanoseconds.
function validStamp(value) {
  return typeof value === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(value)
    && Number.isFinite(Date.parse(value))
}

// Only the local API checks the password. The panel stores no credentials.
export function createPanel(addr = '127.0.0.1:7360') {
  if (!/^127\.0\.0\.1:\d{1,5}$/.test(addr) || Number(addr.split(':')[1]) > 65535)
    throw new Error('O painel exige ZYLPHER_ADDR em 127.0.0.1 com a porta da API.')
  return createServer(async (req, res) => {
    res.setHeader('Content-Security-Policy', "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
    res.setHeader('X-Content-Type-Options', 'nosniff')
    const host = '127.0.0.1:' + req.socket.localPort
    const post = req.method === 'POST'
    if (req.headers.host !== host || (req.method !== 'GET' && (!post || req.headers.origin !== 'http://' + host)))
      return res.writeHead(403).end()

    const asset = !post && assets.get(req.url)
    if (asset) return res.writeHead(200, { 'Content-Type': asset[0] }).end(asset[1])
    const qr = !post && /^\/qr\/([\w-]{1,64})$/.exec(req.url)
    const notice = notices.get(req.url)
    const route = /^\/sessions\/([\w-]{1,64})(?:\/([a-z]+(?:\/[a-z]+)?))?(?:\?([^?]*))?$/.exec(req.url)
    const [, name, action = '', query] = route ?? []
    if (post) {
      if (req.url !== '/sessions' && !(route && (
        (['start', 'stop', 'confirm/logout', 'confirm/delete'].includes(action) && query === undefined)
        || ['text', 'media'].includes(action)))) return res.writeHead(403).end()
    } else if (!qr && !notice && req.url !== '/' && req.url !== '/new' && !(route && (
      (['', 'logout', 'delete', 'chats', 'contacts', 'activity'].includes(action) && query === undefined)
      || ['chat', 'file'].includes(action)))) return res.writeHead(404).end()
    res.setHeader('Cache-Control', 'no-store')
    res.setHeader('Referrer-Policy', qr ? 'no-referrer' : 'same-origin')
    const challenge = () => res.writeHead(401, {
      'WWW-Authenticate': 'Basic realm="Zylpher - usuario zylpher e chave da API como senha", charset="UTF-8"',
    }).end()
    const basic = /^Basic (\S+)$/i.exec(req.headers.authorization ?? '')
    const key = basic && /^zylpher:(.+)$/.exec(Buffer.from(basic[1], 'base64').toString())?.[1]
    if (!key) return challenge()

    const request = async (path, method = 'GET', body, type, stamp) => {
      const headers = { Authorization: 'Bearer ' + key }
      if (type) headers['Content-Type'] = type
      if (stamp) headers['If-Match'] = '"' + stamp + '"'
      const result = await fetch('http://' + addr + path, {
        method, headers, body, redirect: 'error',
        signal: AbortSignal.timeout(method === 'GET' && action !== 'file' ? 10000 : 35000),
      }).catch(() => null)
      if (result && !result.ok) await result.body?.cancel().catch(() => {})
      return result
    }
    const read = async path => {
      const result = await request(path)
      if (result?.status === 401) throw challenge
      if (!result?.ok) return null
      return (path === '/metrics' ? result.text() : result.json()).catch(() => null)
    }
    const show = (content, title) => res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
      .end(page(content, title))
    const redirect = location => res.writeHead(303, { Location: location }).end()
    const root = '/sessions/' + name
    const params = new URLSearchParams(query)
    const jid = params.getAll('to').length === 1 && chatID(params.get('to'))
    try {
      if (post) {
        if (action === 'text' || action === 'media') {
          if (!jid || [...params.keys()].length !== 1) return redirect('/?invalido')
          const back = chatURL(name, jid)
          const form = await readForm(req, action === 'media').catch(() => null)
          const payload = form && sendBody(form, jid, action)
          if (!payload) return redirect(back + '&notice=invalid')
          const stamp = form.get('updated_at')
          if (!validStamp(stamp)) return redirect(back + '&notice=changed')
          const result = await request(root + '/messages/' + action + '/conditional' + payload.query,
            'POST', payload.body, payload.type, stamp)
          if (result?.status === 401) return challenge()
          if (result?.status === 412) return redirect(back + '&notice=changed')
          if (result?.status === 404) return redirect(back + '&notice=unavailable')
          if (result?.status === 400) return redirect(back + '&notice=invalid')
          const sent = result?.ok && await result.json().catch(() => null)
          const confirmed = sent?.session === name && sent.to === jid && sent.status === 'sent' && sent.id
          return redirect(back + '&notice=' + (confirmed ? 'sent' : 'uncertain'))
        }

        let result, expectedName = name, success = '/'
        if (req.url === '/sessions') {
          const form = await readForm(req).catch(() => null)
          expectedName = form?.get('name')?.trim()
          if (!expectedName || !/^[\w-]{1,64}$/.test(expectedName)) return redirect('/?invalido')
          result = await request('/sessions', 'POST', JSON.stringify({ name: expectedName }), 'application/json')
          success = '/?criada'
        } else if (action.startsWith('confirm/')) {
          const task = action.slice(8)
          const form = await readForm(req).catch(() => null)
          if (form?.get('confirm') !== confirmation(name, task)) return redirect('/?cancelado')
          const current = await read(root)
          if (current?.name !== name || !status.has(current.status) || version(current) !== form.get('version') ||
              ![current.created_at, current.updated_at].every(t => Number.isFinite(Date.parse(t))) ||
              (task === 'delete' && current.status !== 'STOPPED')) return redirect('/?cancelado')
          result = task === 'delete' ? await request(root, 'DELETE') : await request(root + '/logout', 'POST')
          success = task === 'delete' ? '/?excluida' : '/?desvinculada'
        } else {
          result = await request(root + '/' + action, 'POST')
        }
        if (result?.status === 401) return challenge()
        if (result?.status === 409) return redirect('/?conflito')
        if (action === 'confirm/delete') return redirect(result?.status === 204 ? success : '/?falha')
        const session = result?.ok && await result.json().catch(() => null)
        const expected = action === 'start' ? ['STARTING', 'WORKING'] : ['STOPPED']
        return redirect(session?.name === expectedName && expected.includes(session.status) ? success : '/?falha')
      }

      if (qr) return show(pairingView(qr[1], await read('/sessions/' + qr[1] + '/qr')), 'Vincular aparelho')
      if (req.url === '/new') {
        await read('/sessions')
        return show(creation(), 'Nova sessão')
      }
      if (route) {
        if (action === 'activity') {
          const stamp = watchStamp(await read(root + '/chats'))
          if (stamp === null) return res.writeHead(503).end()
          return res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify(stamp))
        }
        if (action === 'file') {
          const id = params.get('id')
          if (!id || !/^[\w-]{1,128}$/.test(id) || params.size !== 1) return redirect('/?invalido')
          const result = await request(root + '/media/' + id)
          if (result?.status === 401) return challenge()
          if (!result?.ok || !result.body) return show(h(Stack, null,
            h(Alert, { variant: 'warning', title: 'Mídia indisponível.' }),
            h(Button, { href: root }, 'Voltar à sessão')), 'Mídia indisponível')
          res.writeHead(200, { 'Content-Type': 'application/octet-stream',
            'Content-Disposition': 'attachment; filename="' + id + '.bin"' })
          return await pipeline(Readable.fromWeb(result.body), res)
        }
        if (action === 'chat') {
          const cursor = params.get('cursor')
          if (!jid || (cursor !== null && !/^[\w-]{1,4096}$/.test(cursor))) return redirect('/?invalido')
          const session = await read(root)
          const stamp = session?.name === name && session.status === 'WORKING' && validStamp(session.updated_at)
            ? session.updated_at : null
          const history = stamp && await read(root + '/chats/' + jid + '/messages' + (cursor ? '?cursor=' + cursor : ''))
          return show(conversation(name, jid, history, params.get('notice'), stamp), 'Conversa')
        }
        if (action === 'chats' || action === 'contacts') {
          const agenda = action === 'contacts'
          const [chats, contacts] = await Promise.all([agenda ? null : read(root + '/chats'), read(root + '/contacts')])
          return show(directory(name, chats, contacts, agenda), agenda ? 'Agenda' : 'Caixa de entrada')
        }
        return show(details(name, await read(root), action), 'Sessão')
      }
      const [sessions, metrics] = await Promise.all([read('/sessions'), read('/metrics')])
      const variant = ['/?criada', '/?desvinculada', '/?excluida'].includes(req.url) ? 'success' : 'warning'
      return show(dashboard(sessions, metrics, notice && { variant, text: notice }), 'Sessões e fila')
    } catch (error) {
      if (res.headersSent) return res.destroy()
      if (error === challenge) return challenge()
      res.writeHead(500).end()
    }
  })
}

if (import.meta.main) {
  createPanel(process.env.ZYLPHER_ADDR).listen(7362, '127.0.0.1', () =>
    console.log('Zylpher em http://127.0.0.1:7362/ · Usuário zylpher · Senha igual à chave da API'))
}
