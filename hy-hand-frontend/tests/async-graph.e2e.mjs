// Run against a production build with a test fixture or a recorded public async schedule.
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { createServer } from 'node:http'
import { extname, join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const [build, evidence, mode] = process.argv.slice(2)
const publicRun = mode === 'public-schedule'
const monthlyWaiting = mode === 'public-monthly-waiting'
const monthlyRun = mode === 'public-monthly' || monthlyWaiting
const names = monthlyRun ? ['evidence-waiting', 'payout-waiting', 'review-waiting', ...(monthlyWaiting ? [] : ['terminal'])] : publicRun ? ['waiting', 'terminal'] : ['waiting', 'queued', 'completed']
const require = createRequire(pathToFileURL(join(process.env.HY_BROWSER_TOOLS || process.cwd(), 'package.json')))
const { chromium } = require('playwright-core')
const phases = Object.fromEntries(await Promise.all(names.map(async name => {
  const snapshot = JSON.parse(await readFile(join(evidence, name + '.json'), 'utf8'))
  return [name, publicRun || monthlyRun ? { graph: snapshot, llm_calls: {} } : snapshot]
})))
let phase = phases[names[0]]
const root = phase.graph.tasks[0]
const mime = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' }
const server = createServer(async (req, res) => {
  try {
    const pathname = new URL(req.url, 'http://localhost').pathname
    if (pathname.startsWith('/api/')) {
      const graph = phase.graph
      const rootTask = graph.tasks[0]
      let data
      if (pathname === '/api/monitoring/sessions') {
        data = { total: 1, sessions: [{ session_id: graph.session_id, task_count: 1,
          agent_name: monthlyRun ? '月结主管 Agent' : '入口测试 Agent', last_task_id: rootTask.task_id, managed: true,
          schedule_id: monthlyRun ? 'test-schedule' : undefined, schedule_name: monthlyRun ? '复杂月结任务' : undefined,
          total_task_count: graph.tasks.length, last_status: rootTask.status, last_time: rootTask.start_time, last_input: rootTask.user_input, activity: graph.activity }] }
      } else if (pathname === '/api/monitoring/tasks') {
        data = { total: 1, tasks: [rootTask] }
      } else if (pathname.endsWith('/graph')) {
        data = graph
      } else if (pathname.endsWith('/llm-calls')) {
        data = phase.llm_calls[pathname.split('/').at(-2)] || []
      } else if (pathname === '/api/auth/me') {
        data = { data: { id: 'test-user', username: 'Tester', role: 'admin' } }
      } else {
        res.writeHead(404).end()
        return
      }
      res.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify(data))
      return
    }
    const path = extname(pathname) ? resolve(build, '.' + pathname) : join(build, 'index.html')
    res.writeHead(200, { 'content-type': mime[extname(path)] || 'application/octet-stream' }).end(await readFile(path))
  } catch {
    if (!res.headersSent) res.writeHead(500)
    res.end()
  }
})
await new Promise(done => server.listen(0, '127.0.0.1', done))
let browser
try {
  browser = await chromium.launch({ executablePath: process.env.HY_BROWSER_CHROME, headless: true })
  const page = await browser.newPage({ viewport: { width: 1440, height: 1040 } })
  await page.clock.install()
  const errors = []
  page.on('pageerror', err => errors.push(err.message))
  await page.addInitScript(() => {
    localStorage.setItem('hy_access_token', 'async-graph-fixture')
    localStorage.setItem('hy_user', JSON.stringify({ id: 'test-user', username: 'Tester', role: 'admin' }))
  })
  const origin = 'http://127.0.0.1:' + server.address().port
  await page.goto(origin + '/runs')
  await page.getByText(`${publicRun || monthlyRun ? 3 : 2} 个等待回调`, { exact: true }).waitFor()
  await page.getByText(monthlyRun ? '月结主管 Agent' : '入口测试 Agent', { exact: true }).waitFor()
  await page.getByText(`${phase.graph.tasks.length} 个任务`, { exact: false }).waitFor()
  if (monthlyRun) await page.getByText('复杂月结任务', { exact: true }).waitFor()
  await page.goto(origin + '/runs/detail?' + new URLSearchParams({ session_id: root.session_id, task_id: root.task_id }))
  const session = page.locator('.round-caption')
  const summary = page.locator('.metrics-header')
  const graph = page.getByRole('region', { name: '调用分支图' })
  const detail = page.getByRole('article', { name: '节点详情' })
  const stage = graph.locator('.canvas-stage')
  await stage.waitFor()
  assert.equal(await detail.count(), 0)
  const canvasBox = await graph.boundingBox()
  const workspaceBox = await page.locator('.workspace').boundingBox()
  assert.ok(canvasBox.height > 360)
  assert.ok(Math.abs(canvasBox.width - workspaceBox.width) < 4)
  const transform = () => stage.evaluate(el => getComputedStyle(el).transform)
  const initialTransform = await transform()
  await page.getByRole('button', { name: '放大', exact: true }).click()
  assert.notEqual(await transform(), initialTransform)
  await page.getByRole('button', { name: '适应画布' }).click()
  const fittedTransform = await transform()
  await page.mouse.move(canvasBox.x + 10, canvasBox.y + 10)
  await page.mouse.down()
  await page.mouse.move(canvasBox.x + 90, canvasBox.y + 70, { steps: 5 })
  await page.mouse.up()
  assert.notEqual(await transform(), fittedTransform)
  await page.getByRole('button', { name: '适应画布' }).click()
  const closeDetail = async () => {
    const close = page.getByRole('button', { name: '关闭节点详情' })
    if (await close.count()) await close.click()
  }
  if (monthlyRun) {
    for (const [name, waiting, tool] of [
      ['evidence-waiting', 3, '外部回调'], ['payout-waiting', 3, '外部回调'], ['review-waiting', 2, '人工审批'],
    ]) {
      phase = phases[name]
      await page.locator('.page-toolbar').getByRole('button', { name: '刷新', exact: true }).click()
      await session.getByText(`${waiting} 个任务等待回调`, { exact: true }).waitFor()
      await summary.getByText('等待回调 · 含下游 Agent').waitFor()
      assert.equal(await graph.getByText('上游等待 · 子任务 等待回调').count(), waiting - 1)
      assert.equal(await graph.getByText('等待子 Agent 完成').count(), 0)
      await closeDetail()
      const delegation = graph.locator('.diagram-node.a2a').filter({ hasText: '上游等待' }).first()
      await delegation.click()
      await page.getByText('子 Agent 完成回调', { exact: true }).waitFor()
      assert.equal((await graph.boundingBox()).width, canvasBox.width)
      assert.equal(await page.getByRole('button', { name: '提交回调结果' }).count(), 0)
      await closeDetail()
      const node = graph.getByRole('button').filter({ hasText: tool }).filter({ hasText: tool === '人工审批' ? '待审批' : '等待回调' })
      // Only the live callback can expose submission or approval actions.
      await node.click()
      if (tool === '人工审批') {
        await page.getByRole('button', { name: '同意审批' }).waitFor()
        await page.getByRole('button', { name: '驳回审批' }).waitFor()
      } else {
        await page.getByRole('button', { name: '提交回调结果' }).waitFor()
      }
      await page.screenshot({ path: join(evidence, name + '.png'), fullPage: true })
    }
    if (!monthlyWaiting) {
      phase = phases.terminal
      await page.clock.fastForward(16000)
      await session.getByText('会话：空闲').waitFor()
      await summary.getByText('已完成 · 含下游 Agent').waitFor()
      await page.getByText('6 次 Agent 委派 · 6 次 MCP 调用', { exact: true }).waitFor()
      const approvalNode = graph.getByRole('button').filter({ hasText: '人工审批' })
      assert.equal(await graph.locator('.diagram-node.callback').count(), 3)
      assert.equal(await approvalNode.getAttribute('aria-pressed'), 'true')
      assert.match(await approvalNode.innerText(), /已同意/)
      assert.equal(await page.getByRole('button', { name: '同意审批' }).count(), 0)
      await page.screenshot({ path: join(evidence, 'completed.png'), fullPage: true })
      await closeDetail()
      await page.getByRole('button', { name: '适应画布' }).click()
      await page.screenshot({ path: join(evidence, 'completed-canvas.png'), fullPage: true })
      // Extend the recorded graph to exercise a chain wider than the viewport.
      const deep = structuredClone(phase.graph)
      let parent = deep.tasks[0]
      for (let i = 1; i <= 14; i++) {
        const id = 'canvas-test-task-' + i
        const span = 'canvas-test-span-' + i
        const call = {
          id: 'canvas-test-call-' + i, task_id: parent.task_id, span_id: span, tool_type: 'a2a',
          tool_name: '长链回归节点 ' + i, status: 'completed', input: { message: 'long chain' }, start_time: parent.start_time
        }
        const calls = deep.calls_by_task[parent.task_id] ||= []
        calls.push(call)
        parent = { ...parent, id, task_id: id, root_span_id: 'root-' + span, result: { ...parent.result, parent_span_id: span } }
        deep.tasks.push(parent)
        deep.calls_by_task[id] = []
      }
      phase = { graph: deep, llm_calls: {} }
      await page.locator('.page-toolbar').getByRole('button', { name: '刷新', exact: true }).click()
      const tail = graph.getByRole('button').filter({ hasText: '长链回归节点 14' })
      await tail.waitFor()
      await page.getByRole('button', { name: '适应画布' }).click()
      const tailBounds = await tail.boundingBox()
      const viewportBounds = await graph.boundingBox()
      assert.ok(tailBounds.x >= viewportBounds.x && tailBounds.x + tailBounds.width <= viewportBounds.x + viewportBounds.width)
      await tail.click()
      await detail.getByRole('heading', { name: '长链回归节点 14' }).waitFor()
      await closeDetail()
    }
    assert.deepEqual(errors, [])
    console.log('Browser: seven-node monthly trace waiting and approval states passed')
  } else {
  await session.getByText('会话：等待回调').waitFor()
  await summary.getByText('等待回调 · 含下游 Agent').waitFor()
  assert.equal(await graph.getByText('上游等待 · 子任务 等待回调').count(), publicRun ? 2 : 1)
  const childWait = graph.getByRole('button').filter({ hasText: '外部回调' })
  await childWait.click()
  await page.getByText(publicRun ? /等待外部银行流水就绪/ : 'wait for export', { exact: !publicRun }).first().waitFor()
  await page.screenshot({ path: join(evidence, 'waiting.png'), fullPage: true })
  if (!publicRun) {
    phase = phases.queued
    await page.clock.fastForward(16000)
    await session.getByText('会话：待执行').waitFor()
    await summary.getByText('待执行 · 含下游 Agent').waitFor()
    assert.equal(await childWait.getAttribute('aria-pressed'), 'true')
    assert.match(await childWait.innerText(), /已收到/)
    await page.screenshot({ path: join(evidence, 'queued.png'), fullPage: true })
  }
  phase = publicRun ? phases.terminal : phases.completed
  await page.locator('.page-toolbar').getByRole('button', { name: '刷新', exact: true }).click()
  await session.getByText('会话：空闲').waitFor()
  await summary.getByText('已完成 · 含下游 Agent').waitFor()
  await page.getByText(publicRun ? '2 次 Agent 委派 · 2 次 MCP 调用' : '3 次 Agent 委派 · 4 次 MCP 调用', { exact: true }).waitFor()
  assert.match(await childWait.innerText(), /已收到/)
  assert.equal(await childWait.getAttribute('aria-pressed'), 'true')
  await page.screenshot({ path: join(evidence, 'completed.png'), fullPage: true })
  assert.deepEqual(errors, [])
  console.log(`Browser: session, run, and call nodes agree across ${names.join(', ')} snapshots`)
  }
} finally {
  await browser?.close()
  server.close()
}
