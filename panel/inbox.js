const search = document.querySelector('#filter')
if (search) {
  const normalize = value => value.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('pt-BR')
  const results = Array.from(document.querySelectorAll('[data-result]'), row => [row, normalize(row.textContent)])
  function filter() {
    const query = normalize(search.value.trim())
    let total = 0
    for (const [row, text] of results) {
      row.hidden = !text.includes(query)
      if (!row.hidden) total++
    }
    document.querySelector('#matches').textContent = total === 1 ? '1 resultado' : total + ' resultados'
  }
  search.addEventListener('input', filter)
  window.addEventListener('pageshow', filter)
}

const watch = document.querySelector('#watch')
if (watch) {
  const output = document.querySelector('#activity')
  const title = document.title
  let timer
  let generation = 0
  async function check(current) {
    try {
      const response = await fetch(watch.dataset.url, { cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(10000) })
      if (!response.ok) throw new Error()
      const latest = await response.json()
      if (current !== generation) return
      if (latest > Number(watch.dataset.stamp)) {
        document.title = 'Nova atividade | Zylpher'
        output.textContent = 'Há atividade nova. Atualize a caixa de entrada.'
        return
      }
      output.textContent = 'Avisos ativados nesta aba.'
    } catch {
      if (current === generation) output.textContent = 'Não foi possível consultar a atividade. Tentaremos novamente.'
    }
    if (current === generation) timer = setTimeout(check, 30000, current)
  }
  function toggle() {
    generation++
    clearTimeout(timer)
    document.title = title
    output.textContent = ''
    if (watch.checked) check(generation)
  }
  watch.addEventListener('change', toggle)
  window.addEventListener('pageshow', toggle)
}
