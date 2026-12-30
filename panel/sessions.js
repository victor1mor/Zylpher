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
export function watchStamp(chats) {
  if (!Array.isArray(chats)) return null
  return chats.reduce((max, chat) => Math.max(max, Date.parse(chat?.last_message_at) || 0), 0)
}

function filter(label, items) {
  return h(Stack, null,
    h(Field, { label }, h(Input, { type: 'search', id: 'filter', autoComplete: 'off', maxLength: 128 })),
    h(Text, { id: 'matches', role: 'status', tone: 'muted' }, items.length + ' registros'),
    items)
}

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
        'data-stamp': watchStamp(chats), 'data-url': root + '/activity' }),
      h(Text, { id: 'activity', role: 'status', weight: 'semibold' })),
    !agenda && !Array.isArray(contacts) && h(Alert, { variant: 'warning', title: 'Agenda indisponível. Os nomes podem faltar.' }),
    h(Heading, { level: 2 }, agenda ? 'Contatos' : 'Conversas'),
    !valid ? h(Alert, { variant: 'warning', title: 'Lista indisponível. Confira a conexão da sessão.' })
      : !rows.length ? h(Text, null, agenda ? 'Nenhum contato disponível.' : 'Nenhuma conversa disponível.')
      : filter('Buscar por nome ou identificador', rows.map(({ jid, last_message_at }, i) => {
        const contact = names.get(jid)
        return h('article', { key: i, 'data-result': true }, h(Card, null, h(Stack, { gap: '2' },
          contact && h(Text, { weight: 'semibold' }, sessionName(contact)),
          chatID(jid) === jid ? h(Link, { href: chatURL(name, jid) }, 'Abrir ', sessionName(jid))
            : h(Text, null, sessionName(jid)),
          !agenda && h(Text, { tone: 'muted' }, 'Última atividade em ' + formatDate(last_message_at)))))
      })))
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

function historyItem(item, index) {
  const text = item.text ?? ''
  const kind = item.kind && item.kind !== 'text' ? historyKinds.get(item.kind) ?? 'Outro formato' : null
  return h('article', { key: index, 'data-result': true }, h(Card, null, h(Stack, { gap: '2' },
    h(Text, { weight: 'semibold' }, item.from_me === true ? 'Você' : sessionName(item.from),
      ' em ', formatDate(item.timestamp), item.edited === true && ' (editada)'),
    kind && h(Text, { tone: 'muted' }, kind),
    text.trim() ? h(Text, null, text.split(/\r?\n/).map((line, i) =>
      h('span', { key: i }, i > 0 && h('br'), line.split(/(\S{15,})/u).map((part, j) =>
        j % 2 ? h('span', { key: j }, sessionName(part)) : part))))
      : !kind && h(Text, { tone: 'muted' }, 'Mensagem sem texto'))))
}

export function conversation(name, jid, history, notice, stamp) {
  const root = '/sessions/' + name
  const dest = '?to=' + encodeURIComponent(jid)
  const base = chatURL(name, jid)
  const items = history?.items
  const valid = Array.isArray(items) && items.every(item => item && typeof (item.text ?? '') === 'string'
    && (item.from_me === true || typeof item.from === 'string'))
  const messages = {
    sent: 'O motor confirmou o envio.',
    uncertain: 'Envio sem confirmação. Confira o WhatsApp antes de repetir para evitar duplicação.',
    invalid: 'Confira os campos e o tamanho do arquivo. Nada foi enviado.',
    changed: 'A sessão mudou ou a versão não pôde ser confirmada. Nada foi enviado. Reabra a conversa e confira o destinatário.',
    unavailable: 'Envio bloqueado. Confira se a sessão existe e se o motor aceita envios condicionais.',
  }
  const canSend = stamp && notice !== 'changed' && notice !== 'unavailable'
  return h(Stack, { gap: '5' }, top('Conversa', name),
    h(Text, { weight: 'semibold' }, 'Destinatário ', sessionName(jid)),
    h(Cluster, null, h(Button, { href: root + '/chats', variant: 'outline' }, 'Caixa de entrada'),
      h(Button, { href: root + '/contacts', variant: 'outline' }, 'Agenda'),
      h(Button, { href: base, variant: 'outline' }, canSend ? 'Atualizar' : 'Reabrir conversa')),
    Object.hasOwn(messages, notice) && h(Alert, { variant: notice === 'sent' ? 'success' : 'warning', title: messages[notice] }),
    !stamp && notice !== 'changed' && notice !== 'unavailable' && h(Alert, { variant: 'warning',
      title: 'Envio bloqueado. Confira a conexão da sessão e reabra a conversa.' }),
    canSend && h(Stack, { gap: '5' },
    h(Heading, { level: 2 }, 'Enviar texto'),
    h('form', { method: 'post', action: root + '/text' + dest }, h(Stack, null,
      h(Field, { label: 'Mensagem', required: true }, h(Textarea, { name: 'text', rows: 3, maxLength: 4096 })),
      h(Cluster, null, h(Button, { type: 'submit', name: 'updated_at', value: stamp }, 'Enviar texto')))),
    h(Heading, { level: 2 }, 'Enviar mídia'),
    h('form', { method: 'post', action: root + '/media' + dest, encType: 'multipart/form-data' },
      h(Stack, null,
        h(Cluster, { role: 'radiogroup', 'aria-label': 'Tipo de mídia' },
          Array.from(kinds, ([value, label]) => h(Radio, { key: value, name: 'kind', label, value, required: true }))),
        h(Field, { label: 'Arquivo', description: 'Até 16 MiB, sujeito ao limite do motor.', required: true },
          h(Input, { type: 'file', name: 'file' })),
        h(Field, { label: 'Legenda opcional', description: 'Somente para imagem, vídeo ou documento.' },
          h(Input, { name: 'caption', maxLength: 1024 })),
        h(Cluster, null, h(Button, { type: 'submit', name: 'updated_at', value: stamp }, 'Enviar mídia'))))),
    h(Heading, { level: 2 }, 'Histórico da conversa'),
    h(Text, { tone: 'muted' }, 'A busca cobre esta página do histórico local. O histórico ampliado inclui mensagens próprias e identifica os formatos de mídia.'),
    !valid ? h(Alert, { variant: 'warning', title: 'Histórico indisponível. Confira a conexão da sessão.' })
      : !items.length ? h(Text, null, 'Nenhuma mensagem disponível.')
      : filter('Buscar nesta página', items.map(historyItem)),
    valid && typeof history.next_cursor === 'string' && /^[\w-]{1,4096}$/.test(history.next_cursor) &&
      h(Cluster, null, h(Button, { href: base + '&cursor=' + history.next_cursor }, 'Próxima página')))
}
