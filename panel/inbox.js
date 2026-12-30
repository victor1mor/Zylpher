document.querySelector('#notice')?.focus()

const search = document.querySelector('#filter')
if (search) {
  const normalize = value => value.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('pt-BR')
  const results = Array.from(document.querySelectorAll('[data-result]'), row => ({
    row, text: normalize(row.dataset.search ?? row.textContent),
    tags: row.dataset.tags?.split(' '), lists: JSON.parse(row.dataset.lists ?? '[]'),
  }))
  const checks = Array.from(document.querySelectorAll('#chat-filters input[type="checkbox"]'))
  const list = document.querySelectorAll('input[name="list"][type="radio"]')
  function filter() {
    const query = normalize(search.value.trim())
    const required = checks.filter(input => input.checked).map(input => input.id)
    const selected = Array.from(list).find(input => input.checked)?.value
    let total = 0
    for (const { row, text, tags, lists } of results) {
      row.hidden = !text.includes(query) || !required.every(tag => tags.includes(tag)) || !!selected && !lists.includes(selected)
      if (!row.hidden) total++
    }
    const matches = document.querySelector('#matches')
    const count = total === 1 ? '1 resultado' : total + ' resultados'
    if (matches.textContent !== count) matches.textContent = count
  }
  document.querySelector('#clear-filter').addEventListener('click', () => {
    search.value = ''
    for (const input of checks) input.checked = false
    for (const input of list) input.checked = input.defaultChecked
    filter()
    search.focus()
  })
  search.addEventListener('input', filter)
  for (const input of [...checks, ...list]) input.addEventListener('change', filter)
  window.addEventListener('pageshow', filter)
}

const media = document.querySelector('#send-media')
if (media) {
  const { file, kind, caption } = media.elements
  const output = document.querySelector('#file-status')
  function inspectMedia() {
    const selected = file.files[0]
    const blocked = kind.value === 'audio' || kind.value === 'sticker'
    caption.disabled = blocked
    const error = !selected ? '' : !selected.size ? 'O arquivo está vazio.'
      : selected.size > 16 * 1024 ** 2 ? 'O arquivo excede o limite de 16 MiB.' : ''
    file.setCustomValidity(error)
    const size = selected && (selected.size / 1024 ** 2).toLocaleString('pt-BR', { maximumFractionDigits: 2 })
    output.textContent = error || [(selected && size + ' MiB'), blocked && 'Este formato não envia a legenda.']
      .filter(Boolean).join(' · ')
  }
  media.addEventListener('change', inspectMedia)
  window.addEventListener('pageshow', inspectMedia)
}

const watch = document.querySelector('#watch')
if (watch) {
  const output = document.querySelector('#activity')
  const only = document.querySelector('#only-alerts')
  const notify = document.querySelector('#notify')
  const permission = document.querySelector('#permission')
  const title = document.title
  let timer
  let generation = 0
  let stamp
  let notification
  const seen = { stamp: Number(watch.dataset.stamp), alerts: Number(watch.dataset.alerts) }
  async function enableNotifications() {
    notification?.close()
    permission.textContent = ''
    if (!notify.checked) return
    let allowed = false
    try {
      allowed = await Notification.requestPermission() === 'granted'
    } catch {}
    if (!notify.checked) return
    if (!allowed) {
      notify.checked = false
      permission.textContent = 'Notificações do sistema indisponíveis. Os avisos desta aba estão ativos.'
    }
    if (!watch.checked) {
      watch.checked = true
      toggle()
    }
  }
  async function check(current) {
    try {
      const response = await fetch(watch.dataset.url + (only.checked ? '/alerts' : ''),
        { cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(10000) })
      if (!response.ok) throw new Error()
      const latest = await response.json()
      if (current !== generation) return
      if (!Number.isFinite(latest)) throw new Error()
      if (latest > seen[stamp]) {
        seen[stamp] = latest
        document.title = 'Nova atividade | Zylpher'
        if (notify.checked) {
          try {
            notification?.close()
            notification = new Notification(document.title)
          } catch {
            notify.checked = false
            permission.textContent = 'O navegador bloqueou a notificação do sistema.'
          }
        }
      }
      const message = document.title === title ? 'Avisos ativados nesta aba.'
        : 'Há atividade nova. Atualize a caixa de entrada.'
      if (output.textContent !== message) output.textContent = message
    } catch {
      if (current === generation) output.textContent = 'Não foi possível consultar a atividade. Tentaremos novamente.'
    }
    if (current === generation) timer = setTimeout(check, 30000, current)
  }
  function toggle() {
    generation++
    clearTimeout(timer)
    notification?.close()
    document.title = title
    output.textContent = ''
    stamp = only.checked ? 'alerts' : 'stamp'
    if (watch.checked) check(generation)
  }
  notify.addEventListener('change', enableNotifications)
  only.addEventListener('change', toggle)
  watch.addEventListener('change', () => {
    if (!watch.checked) {
      notify.checked = false
      permission.textContent = ''
    }
    toggle()
  })
  window.addEventListener('pageshow', toggle)
  window.addEventListener('pagehide', () => {
    generation++
    clearTimeout(timer)
    notification?.close()
  })
}
