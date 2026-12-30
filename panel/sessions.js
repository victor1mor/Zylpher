import { createElement as h } from 'react'
import {
  Alert, Badge, Button, Card, Checkbox, Cluster, Field, Heading, Input, Link,
  Radio, Stack, Text, Textarea,
} from '@aurea-uds/react'

export const status = new Map([
  ['WORKING', ['Conectada', 'success']], ['STOPPED', ['Parada', 'neutral']],
  ['STARTING', ['Iniciando', 'info']], ['FAILED', ['Falha', 'danger']],
])
export const date = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'medium' })
const formatDate = value => Number.isFinite(Date.parse(value)) ? date.format(new Date(value)) : 'Sem data'

export function sessionName(name) {
  return name.match(/.{1,5}/gu)?.map((part, i) => i ? [h('wbr', { key: i }), part] : part)
}

// Avoid word breaks in ordinary names. Assistive tools can read them as spaces.
const readable = name => /\S{15,}/u.test(name) ? sessionName(name) : name

function top(title, name) {
  return h(Stack, null,
    h(Cluster, null, h(Link, { href: '/' }, 'Sessões'),
      name && h(Link, { href: '/sessions/' + name }, 'Sessão ', sessionName(name))),
    h(Heading, { level: 1 }, title))
}

export function creation() {
  return h(Stack, { gap: '5' }, top('Nova sessão'),
    h('form', { method: 'post', action: '/sessions' }, h(Stack, { gap: '5' },
      h(Field, { label: 'Nome da sessão', required: true,
        description: 'Use até 64 letras sem acento, números, hífen ou sublinhado.' },
        h(Input, { name: 'name', maxLength: 64, pattern: '[a-zA-Z0-9_\\-]+', autoComplete: 'off' })),
      h(Cluster, null, h(Button, { type: 'submit' }, 'Criar sessão'),
        h(Button, { href: '/', variant: 'outline' }, 'Cancelar')))))
}

export const version = s => s.created_at + '/' + s.updated_at
export const confirmation = (name, task) => (task === 'delete' ? 'EXCLUIR ' : 'DESVINCULAR ') + name

export function details(name, s, task) {
  const root = '/sessions/' + name
  const remove = task === 'delete'
  const verb = remove ? 'Excluir sessão' : 'Desvincular aparelho'
  const heading = top(task ? verb : 'Detalhes da sessão', name)
  if (s?.name !== name || !status.has(s.status))
    return h(Stack, null, heading, h(Alert, { variant: 'warning', title: 'Sessão indisponível.' }))
  const [label, variant] = status.get(s.status)
  const stopped = s.status === 'STOPPED'
  if (task) {
    if ((remove && !stopped) || ![s.created_at, s.updated_at].every(t => Number.isFinite(Date.parse(t))))
      return h(Stack, null, heading, h(Alert, { variant: 'warning', title: 'Confira o estado da sessão antes de continuar.' }))
    return h(Stack, { gap: '5' }, heading,
      h(Alert, { variant: 'warning', title: remove ? 'A exclusão é permanente.' : 'O aparelho perderá o vínculo.' },
        remove ? 'O motor tentará encerrar o vínculo. A sessão, suas credenciais, mídias armazenadas e eventos pendentes serão apagados.'
          : 'A sessão ficará parada. Para conectar de novo será necessário vincular o aparelho.'),
      h(Text, null, 'Digite exatamente ', h(Text, { weight: 'semibold' }, remove ? 'EXCLUIR ' : 'DESVINCULAR ', sessionName(name))),
      h('form', { method: 'post', action: root + '/confirm/' + task },
        h(Stack, { gap: '5' }, h(Field, { label: 'Confirmação', required: true },
          h(Input, { name: 'confirm', autoComplete: 'off', maxLength: 80, spellCheck: false })),
          h(Cluster, null, h(Button, { href: root, variant: 'outline' }, 'Cancelar'),
            h(Button, { type: 'submit', name: 'version', value: version(s), variant: 'danger' }, verb)))))
  }
  return h(Stack, { gap: '5' }, heading,
    h(Cluster, null, h(Badge, { variant, size: 'lg', dot: true }, label),
      h(Text, null, 'Criada em ' + formatDate(s.created_at)),
      h(Text, null, 'Última alteração em ' + formatDate(s.updated_at))),
    h(Cluster, null,
      s.status === 'WORKING' && h(Button, { href: root + '/chats' }, 'Caixa de entrada'),
      s.status === 'WORKING' && h(Button, { href: root + '/contacts', variant: 'outline' }, 'Agenda'),
      s.status === 'STARTING' && h(Button, { href: '/qr/' + name }, 'Ver QR'),
      h(Button, { href: root, variant: 'outline' }, 'Atualizar')),
    h(Heading, { level: 2 }, 'Mídia recebida'),
    h('form', { method: 'get', action: root + '/file' }, h(Stack, null,
      h(Field, { label: 'Identificador da mídia', required: true,
        description: 'Use o campo media.id do evento recebido pelo webhook.' },
        h(Input, { name: 'id', autoComplete: 'off', maxLength: 128, pattern: '[a-zA-Z0-9_\\-]+' })),
      h(Cluster, null, h(Button, { type: 'submit', variant: 'outline' }, 'Baixar arquivo')))),
    h(Heading, { level: 2 }, 'Gerenciar vínculo'),
    h(Text, null, 'Desvincular exige novo pareamento. Para excluir a sessão, pare primeiro.'),
    h(Cluster, null, h(Button, { href: root + '/logout', variant: 'outline' }, 'Desvincular aparelho'),
      stopped && h(Button, { href: root + '/delete', variant: 'outline' }, 'Excluir sessão')))
}

export function chatID(value) {
  if (/^\+?[1-9]\d{7,14}$/.test(value)) return value.replace(/^\+/, '') + '@s.whatsapp.net'
  return /^(?:[1-9]\d{7,14}@s\.whatsapp\.net|\d{1,20}@lid|\d{1,20}(?:-\d{1,20})?@g\.us)$/.test(value) ? value : null
}

export const chatURL = (name, jid) => '/sessions/' + name + '/chat?to=' + encodeURIComponent(jid)
export function watchStamp(chats, alertsOnly = false) {
  if (!Array.isArray(chats)) return null
  return chats.reduce((max, chat) => alertsOnly && !chat?.local_alert ? max
    : Math.max(max, Date.parse(chat?.last_message_at) || 0), 0)
}

function filter(label, items, rows) {
  const lists = rows && [...new Set(rows.flatMap(chatLists))].sort((a, b) => a.localeCompare(b, 'pt-BR'))
  return h(Stack, null,
    h(Field, { label }, h(Input, { type: 'search', id: 'filter', autoComplete: 'off', maxLength: 128 })),
    rows && h(Cluster, { id: 'chat-filters', role: 'group', 'aria-label': 'Filtrar conversas' },
      h(Checkbox, { id: 'favorites', label: 'Favoritas' }),
      h(Checkbox, { id: 'unread', label: 'Não lidas' }),
      h(Checkbox, { id: 'groups', label: 'Grupos' }),
      h(Checkbox, { id: 'archived', label: 'Arquivadas' }),
      h(Checkbox, { id: 'muted', label: 'Silenciadas' }),
      h(Checkbox, { id: 'pinned', label: 'Fixadas' }),
      h(Checkbox, { id: 'alert', label: 'Com alerta local' })),
    lists?.length > 0 && h(Cluster, { role: 'radiogroup', 'aria-label': 'Listas locais' },
      h(Radio, { name: 'list', value: '', defaultChecked: true, label: 'Todas as listas' }),
      lists.map(label => h(Radio, { key: label, name: 'list', value: label, label: readable(label), 'aria-label': label }))),
    h(Cluster, null,
      h(Button, { id: 'clear-filter', type: 'button', variant: 'outline' }, 'Limpar filtros da página'),
      h(Text, { id: 'matches', role: 'status', 'aria-atomic': true, tone: 'muted' }, items.length + ' registros')),
    items)
}

const chatLists = row => Array.isArray(row.local_lists) ? row.local_lists.filter(v => typeof v === 'string' && v) : []
const unreadCount = row => Number.isSafeInteger(row.local_unread_count) && row.local_unread_count >= 0
  ? row.local_unread_count : null

export function directory(name, chats, contacts, agenda) {
  const root = '/sessions/' + name
  const title = agenda ? 'Agenda' : 'Caixa de entrada'
  const rows = agenda ? contacts : chats
  const valid = Array.isArray(rows) && rows.every(item => typeof item?.jid === 'string')
  const names = new Map()
  if (Array.isArray(contacts)) {
    for (const item of contacts)
      if (typeof item?.name === 'string') names.set(item.jid, item.name)
  }
  return h(Stack, { gap: '5' }, top(title, name),
    h(Cluster, null,
      h(Button, { href: root + (agenda ? '/chats' : '/contacts'), variant: 'outline' }, agenda ? 'Caixa de entrada' : 'Agenda'),
      h(Button, { href: root + (agenda ? '/contacts' : '/chats'), leadingIcon: 'arrows-clockwise' }, 'Atualizar')),
    h('form', { method: 'get', action: root + '/chat' }, h(Stack, null,
      h(Field, { label: 'Abrir outra conversa', description: 'Número com DDI e DDD ou identificador da conversa.', required: true },
        h(Input, { name: 'to', maxLength: 64, autoComplete: 'off' })),
      h(Cluster, null, h(Button, { type: 'submit', variant: 'outline' }, 'Abrir conversa')))),
    !agenda && valid && h(Stack, { gap: '2' },
      h(Checkbox, { id: 'watch', label: 'Avisar nesta aba sobre novas atividades',
        description: 'Consulta a lista a cada 30 segundos enquanto a aba estiver aberta.',
        'data-stamp': watchStamp(chats), 'data-alerts': watchStamp(chats, true), 'data-url': root + '/activity' }),
      h(Checkbox, { id: 'only-alerts', label: 'Apenas conversas com alerta local' }),
      h(Checkbox, { id: 'notify', label: 'Mostrar também uma notificação do sistema',
        description: 'Opcional. O navegador pode pedir permissão. Nenhum nome ou texto será exibido.' }),
      h(Text, { id: 'activity', role: 'status', 'aria-atomic': true, weight: 'semibold' }),
      h(Text, { id: 'permission', role: 'status', tone: 'muted' })),
    !agenda && !Array.isArray(contacts) && h(Alert, { variant: 'warning', title: 'Agenda indisponível. Os nomes podem faltar.' }),
    h(Heading, { level: 2 }, agenda ? 'Contatos' : 'Conversas'),
    !valid ? h(Alert, { variant: 'warning', title: 'Lista indisponível. Confira a conexão da sessão.' })
      : !rows.length ? h(Text, null, agenda ? 'Nenhum contato disponível.' : 'Nenhuma conversa disponível.')
      : filter('Buscar por nome ou identificador', rows.map((row, i) => {
        const { jid, last_message_at } = row
        const contact = names.get(jid)
        const unread = unreadCount(row)
        const flags = {
          favorites: row.local_favorite && 'Favorita', groups: jid.endsWith('@g.us') && 'Grupo',
          unread: unread === null ? (row.marked_unread_at_sync || row.unread_at_sync > 0) && 'Não lida na sincronização'
            : unread > 0 && (unread === 1 ? '1 não lida' : unread + ' não lidas'),
          archived: row.archived && 'Arquivada', muted: row.muted && 'Silenciada',
          pinned: row.pinned && 'Fixada', alert: row.local_alert && 'Alerta local',
        }
        const tags = Object.keys(flags).filter(key => flags[key])
        const lists = chatLists(row)
        return h('article', { key: i, 'data-result': true, 'data-tags': tags.join(' '),
          'data-lists': JSON.stringify(lists), 'data-search': (contact ?? '') + ' ' + jid },
        h(Card, null, h(Stack, { gap: '2' },
          contact && h(Text, { weight: 'semibold' }, readable(contact)),
          chatID(jid) === jid ? h(Link, { href: chatURL(name, jid),
            'aria-label': 'Abrir ' + (contact ? contact + ' ' : '') + jid }, 'Abrir ', readable(jid))
            : h(Text, null, readable(jid)),
          !agenda && tags.length + lists.length > 0 && h(Cluster, { gap: '2' },
            tags.map(key => h(Badge, { key, variant: key === 'unread' ? 'primary' : 'neutral' }, flags[key])),
            lists.map(list => h(Text, { key: 'list-' + list }, 'Lista ', readable(list)))),
          !agenda && h(Text, { tone: 'muted' }, 'Última atividade em ' + formatDate(last_message_at)))))
      }), agenda ? null : rows))
}

const kinds = new Map([['image', 'Imagem'], ['video', 'Vídeo'], ['audio', 'Áudio'],
  ['document', 'Documento'], ['sticker', 'Figurinha']])
const historyKinds = new Map([...kinds, ['location', 'Localização'], ['contact', 'Contato'],
  ['album', 'Álbum'], ['video_note', 'Recado de vídeo'], ['sticker_pack', 'Pacote de figurinhas'], ['poll', 'Enquete']])

export function sendBody(form, jid, kind) {
  if (kind === 'text') {
    const text = form.get('text')
    if (typeof text !== 'string' || !text.trim() || text.length > 4096) return null
    return { body: JSON.stringify({ to: jid, text }), type: 'application/json', query: '' }
  }
  const file = form.get('file')
  const media = form.get('kind')
  const caption = form.get('caption') ?? ''
  if (!(file instanceof File) || !file.size || file.size > 16 * 1024 ** 2 ||
      !kinds.has(media) || typeof caption !== 'string' || caption.length > 1024 ||
      (caption && ['audio', 'sticker'].includes(media))) return null
  const params = new URLSearchParams({ to: jid, kind: media })
  if (caption) params.set('caption', caption)
  if (media === 'document') params.set('file_name', file.name)
  return { body: file, type: file.type || 'application/octet-stream', query: '?' + params }
}

function hidden(name, value) {
  return h('input', { key: name, type: 'hidden', name, value })
}

function localAction(url, stamp, action, enabled, label, fields = {}, input, context) {
  return h('form', { method: 'post', action: url },
    hidden('action', action), hidden('enabled', String(enabled)),
    Object.entries(fields).map(([name, value]) => hidden(name, value)),
    h(Cluster, null, input,
      h(Button, { type: 'submit', variant: 'outline', name: 'updated_at', value: stamp,
        'aria-label': context ? label + ' ' + context : undefined }, label)))
}

function controls(row, url, stamp) {
  const unread = unreadCount(row)
  const lists = chatLists(row)
  return h(Stack, { gap: '3' },
    h(Heading, { level: 2, id: 'preferences', tabIndex: -1 }, 'Preferências locais'),
    h(Text, { tone: 'muted' }, 'Estas opções valem apenas na Zylpher. A leitura local não envia recibo ao WhatsApp.'),
    h(Cluster, null,
      localAction(url, stamp, 'local_favorite', !row.local_favorite, row.local_favorite ? 'Remover dos favoritos' : 'Adicionar aos favoritos'),
      localAction(url, stamp, 'local_alert', !row.local_alert, row.local_alert ? 'Desativar alerta local' : 'Ativar alerta local'),
      unread !== null && localAction(url, stamp, 'local_unread', unread === 0, unread ? 'Marcar como lida' : 'Marcar como não lida')),
    lists.map(list => h(Cluster, { key: list },
      h(Text, null, readable(list)),
      localAction(url, stamp, 'local_list', false, 'Remover da lista', { list }, null, list))),
    localAction(url, stamp, 'local_list', true, 'Adicionar à lista', {},
      h(Field, { label: 'Nome da lista', required: true },
        h(Input, { name: 'list', maxLength: 48, autoComplete: 'off' }))))
}

const fileID = /^[\w-]{1,128}$/
const hash = /^[a-f0-9]{64}$/
export function attachment(id, sha) {
  return typeof id === 'string' && fileID.test(id) && typeof sha === 'string' && hash.test(sha)
}

function historyItem(item, index, url, stamp) {
  const text = item.text ?? ''
  const kind = item.kind && item.kind !== 'text' ? historyKinds.get(item.kind) ?? 'Outro formato' : null
  const time = formatDate(item.timestamp)
  const author = item.from_me === true ? 'Você' : item.from
  const pin = stamp && typeof item.id === 'string' && item.id && typeof item.from === 'string' && item.from
  const media = stamp && attachment(item.media_id, item.media_sha256)
  const context = 'da mensagem ' + (index + 1) + ' de ' + author + ' em ' + time
  return h('article', { key: index, 'data-result': true, 'data-search': author + ' ' + text + ' ' + (kind ?? '') },
    h(Card, null, h(Stack, { gap: '2' },
      h(Text, { weight: 'semibold' }, item.from_me === true ? 'Você' : readable(item.from),
        ' em ', time, item.edited === true && ' (editada)'),
      item.local_pinned && h(Text, { weight: 'semibold' }, 'Fixada na Zylpher'),
      kind && h(Text, { tone: 'muted' }, kind),
      text.trim() ? h(Text, null, text.split(/\r?\n/).map((line, i) =>
        h('span', { key: i }, i > 0 && h('br'), line.split(/(\S{15,})/u).map((part, j) =>
          j % 2 ? h('span', { key: j }, sessionName(part)) : part))))
        : !kind && h(Text, { tone: 'muted' }, 'Mensagem sem texto'),
      (pin || media) && h(Cluster, null,
        pin && localAction(url, stamp, 'local_pin_message', !item.local_pinned,
          item.local_pinned ? 'Desafixar' : 'Fixar', { id: item.id, sender: item.from }, null, context.replace(/^da /, '')),
        media && h('form', { method: 'post', action: url.replace('/settings?', '/attachment?') },
          hidden('id', item.media_id), hidden('sha', item.media_sha256),
          h(Button, { type: 'submit', variant: 'outline', name: 'updated_at', value: stamp,
            'aria-label': 'Baixar arquivo ' + context }, 'Baixar arquivo'))))))
}

export function conversation(name, jid, history, notice, stamp, row, filters, binding) {
  const root = '/sessions/' + name
  const dest = '?to=' + encodeURIComponent(jid)
  const base = chatURL(name, jid)
  const query = filters.size ? '&' + filters : ''
  const page = base + query
  const settings = root + '/settings' + dest + query
  const items = history?.items
  const valid = Array.isArray(items) && items.every(item => item && typeof (item.text ?? '') === 'string'
    && (item.from_me === true || typeof item.from === 'string'))
  const messages = {
    sent: 'O motor confirmou o envio.',
    uncertain: 'Envio sem confirmação. Confira o WhatsApp antes de repetir para evitar duplicação.',
    invalid: 'Confira os campos e o tamanho do arquivo. Nada foi enviado.',
    changed: 'A sessão mudou ou a versão não pôde ser confirmada. Nada foi enviado. Reabra a conversa e confira o destinatário.',
    unavailable: 'Envio bloqueado. Confira se a sessão existe e se o motor aceita envios condicionais.',
    saved: 'Preferência local atualizada.',
    failed: 'Não foi possível confirmar a alteração. Atualize a conversa para conferir.',
    requested: 'Pedido aceito pelo motor. Atualize o histórico para verificar se as mensagens chegaram.',
    refused: 'Pedido indisponível. Verifique se a sincronização está ativa e se já existe um pedido em andamento.',
    missing: 'Arquivo indisponível ou diferente do original. O download foi bloqueado.',
  }
  const canSend = !!stamp && notice !== 'changed' && notice !== 'unavailable'
  const first = new URLSearchParams(filters)
  first.delete('cursor')
  const next = new URLSearchParams(first)
  if (valid && typeof history.next_cursor === 'string' && /^[\w-]{1,4096}$/.test(history.next_cursor))
    next.set('cursor', history.next_cursor)
  return h(Stack, { gap: '5' }, top('Conversa', name),
    h(Text, { weight: 'semibold' }, 'Destinatário ', readable(jid)),
    h(Cluster, null, h(Button, { href: root + '/chats', variant: 'outline' }, 'Caixa de entrada'),
      h(Button, { href: root + '/contacts', variant: 'outline' }, 'Agenda'),
      h(Button, { href: canSend ? page : base, variant: 'outline' }, canSend ? 'Atualizar' : 'Reabrir conversa')),
    Object.hasOwn(messages, notice) && h(Alert, { id: 'notice', tabIndex: -1,
      variant: ['sent', 'requested', 'saved'].includes(notice) ? 'success' : 'warning', title: messages[notice] }),
    !stamp && notice !== 'changed' && notice !== 'unavailable' && h(Alert, { variant: 'warning',
      title: 'Envio bloqueado. Confira a conexão da sessão e reabra a conversa.' }),
    canSend && h(Cluster, { role: 'navigation', 'aria-label': 'Atalhos da conversa' },
      h(Link, { href: '#history' }, 'Histórico'),
      h(Link, { href: '#message' }, 'Texto'),
      h(Link, { href: '#media' }, 'Mídia'),
      row && h(Link, { href: '#preferences' }, 'Preferências locais')),
    canSend && h(Stack, { gap: '5' },
      h(Heading, { id: 'message', level: 2, tabIndex: -1 }, 'Enviar texto'),
      h('form', { method: 'post', action: root + '/text' + dest }, h(Stack, null,
        h(Field, { label: 'Mensagem', required: true }, h(Textarea, { name: 'text', rows: 3, maxLength: 4096 })),
        h(Cluster, null, h(Button, { type: 'submit', name: 'updated_at', value: stamp }, 'Enviar texto')))),
      h(Heading, { id: 'media', level: 2, tabIndex: -1 }, 'Enviar mídia'),
      h('form', { id: 'send-media', method: 'post', action: root + '/media' + dest, encType: 'multipart/form-data' },
        h(Stack, null,
          h(Cluster, { role: 'radiogroup', 'aria-label': 'Tipo de mídia' },
            Array.from(kinds, ([value, label]) => h(Radio, { key: value, name: 'kind', label, value, required: true }))),
          h(Field, { label: 'Arquivo', description: 'Até 16 MiB, sujeito ao limite do motor.', required: true },
            h(Input, { type: 'file', name: 'file' })),
          h(Text, { id: 'file-status', role: 'status', 'aria-atomic': true }),
          h(Field, { label: 'Legenda opcional', description: 'Somente para imagem, vídeo ou documento.' },
            h(Input, { name: 'caption', maxLength: 1024 })),
          h(Cluster, null, h(Button, { type: 'submit', name: 'updated_at', value: stamp }, 'Enviar mídia'))))),
    canSend && row && controls(row, settings, stamp),
    h(Heading, { level: 2, id: 'history', tabIndex: -1 }, 'Histórico da conversa'),
    h('form', { method: 'get', action: root + '/chat#history', role: 'search', 'aria-label': 'Histórico da conversa' },
      hidden('to', jid),
      h(Stack, null,
        h(Field, { label: 'Buscar em todo o histórico local',
          description: 'A busca distingue acentos e maiúsculas. O termo ficará no endereço da página.' },
          h(Input, { type: 'search', name: 'search', maxLength: 128, autoComplete: 'off', defaultValue: filters.get('search') ?? '' })),
        h(Checkbox, { name: 'local_pinned', value: 'true', defaultChecked: filters.has('local_pinned'), label: 'Só mensagens fixadas' }),
        h(Cluster, null,
          h(Button, { type: 'submit' }, 'Buscar no histórico'),
          query && h(Link, { href: base + '#history' }, 'Limpar busca')))),
    !valid ? h(Alert, { variant: 'warning', title: 'Histórico indisponível. Confira a conexão da sessão e as opções de histórico.' })
      : !items.length ? h(Text, { role: 'status' }, 'Nenhuma mensagem encontrada.')
      : filter('Filtrar esta página', items.map((item, i) => historyItem(item, i, settings, canSend && stamp))),
    valid && h(Cluster, { role: 'navigation', 'aria-label': 'Páginas do histórico' },
      filters.has('cursor') && h(Button, { href: base + (first.size ? '&' + first : '') + '#history', variant: 'outline' }, 'Primeira página'),
      next.has('cursor') && h(Button, { href: base + '&' + next + '#history' }, 'Próxima página'),
      items.length > 0 && binding && h(Link, { href: page + '&download=true&version=' + encodeURIComponent(binding) },
        'Baixar página em JSON')),
    canSend && valid && h('form', { method: 'post', action: root + '/older' + dest + query },
      h(Stack, { gap: '2' },
        h(Text, { tone: 'muted' }, 'Com sincronização ativa, peça ao celular até 50 mensagens anteriores ao histórico local.'),
        h(Cluster, null, h(Button, { type: 'submit', variant: 'outline', name: 'updated_at', value: stamp }, 'Pedir ao celular')))))
}
