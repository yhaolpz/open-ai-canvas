import { api } from '/scripts/api.js'

// Mirror the append-only job codes in backend/internal/app/studio_jobs.go.
const names = ["助手内部推理","文本生成","分镜规划","H3提示词","剧本规划","分集规划","角色与场景提取","分镜修订","提示词优化","技能编写","视频生成二采","视频生成极速-pi","视频生成极速-Pika","视频生成一采","视频生成低显存","文生图","文生图Turbo","图像编辑","图像编辑Turbo","文生音乐","音色克隆","角色四视图"]
const legacy = {}
const codeOf = (id) => {
  const match = /^a4ab91([0-9a-f]{2})-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.exec(id)
  return match ? parseInt(match[1], 16) : legacy[id]
}

// Only project display lists. Keep /history, job details, media URLs, scheduler
// and websocket events intact for execution tracking, cancellation and recovery.
export function visibleJobs(jobs) {
  if (!Array.isArray(jobs)) return jobs
  return jobs.filter(j => codeOf(j.id) !== 0).map(job => {
    const code = codeOf(job.id)
    if (!names[code]) return job
    const label = '创作台--' + names[code]
    const out = job.preview_output
    if (job.status !== 'completed' || (out && out.mediaType !== 'text')) return job
    return { ...job, preview_output: { mediaType: 'text', nodeId: '8', ...out, filename: label, display_name: label } }
  })
}
const installed = Symbol.for('ahab.studio.jobDisplay')
if (!api[installed] && typeof api.getQueue === 'function' && typeof api.getHistory === 'function') {
  const queue = api.getQueue.bind(api), history = api.getHistory.bind(api)
  api.getQueue = async (...args) => {
    const page = await queue(...args)
    return { ...page, Running: visibleJobs(page.Running), Pending: visibleJobs(page.Pending) }
  }
  api.getHistory = async (...args) => {
    const page = await history(...args)
    if (Array.isArray(page)) return visibleJobs(page)
    return page?.History ? { ...page, History: visibleJobs(page.History) } : page
  }
  api[installed] = true
}
