// 迭代进度可视化：燃尽（剩余任务数 · 理想线 · 规划线）、状态分布、成员负载。
// 完成时间取各任务工作流终态节点的 completedAt；无实例信息的按当日计。
// 规划线按任务计划结束日期（endsOn）绘制：到该日即视为计划完成。
import dayjs from 'dayjs'
import { useTranslation } from 'react-i18next'
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Legend,
  Line,
  LineChart,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import type { InstanceView, MemberView, TaskView } from '../../shared/types'
import { metaLabel, nowInUserTimezone, taskStatusMeta, toUserTimezone, userLabel } from '../../shared/status'

interface ChartsProps {
  tasks: TaskView[]
  workflows: Map<string, InstanceView | undefined>
  members: MemberView[]
  startsOn: string
  endsOn: string
}

const STATUS_COLORS: Record<string, string> = {
  open: '#1677ff',
  done: '#52c41a',
  cancelled: '#bfbfbf',
}

function maxCompletedAt(wf: InstanceView): string | undefined {
  let max: string | undefined
  for (const n of wf.nodes) {
    if (n.completedAt && (!max || n.completedAt > max)) max = n.completedAt
  }
  return max
}

interface BurndownPoint {
  date: string
  remaining: number
  ideal: number
  planned: number
}

function buildBurndown(
  tasks: TaskView[],
  workflows: Map<string, InstanceView | undefined>,
  startsOn: string,
  endsOn: string,
): BurndownPoint[] {
  const total = tasks.length
  const start = dayjs(startsOn)
  if (total === 0 || !start.isValid()) return []
  const end = dayjs(endsOn)
  const today = dayjs(nowInUserTimezone().format('YYYY-MM-DD'))
  const horizon = end.isValid() && end.isAfter(today) ? end : today
  if (horizon.isBefore(start)) return []
  // 计划线可能晚于今日：若任务结束日期更晚，延伸横轴到最大规划结束日。
  let plannedHorizon = horizon
  for (const t of tasks) {
    if (!t.endsOn) continue
    const d = dayjs(t.endsOn).startOf('day')
    if (d.isValid() && d.isAfter(plannedHorizon)) plannedHorizon = d
  }
  const duration = Math.max(1, end.isValid() ? end.diff(start, 'day') : 14)
  const days = Math.min(plannedHorizon.diff(start, 'day') + 1, 365)

  const doneAt: dayjs.Dayjs[] = []
  for (const t of tasks) {
    if (t.status !== 'done') continue
    const wf = workflows.get(t.id)
    const ts = wf ? maxCompletedAt(wf) : undefined
    // completedAt 是 UTC 时间戳：按当前用户时区换算后再取日历日，与界面时间口径一致。
    doneAt.push(ts && dayjs(ts).isValid() ? dayjs(toUserTimezone(ts).format('YYYY-MM-DD')) : today)
  }
  const planEnds: dayjs.Dayjs[] = []
  for (const t of tasks) {
    if (!t.endsOn) continue
    const d = dayjs(t.endsOn).startOf('day')
    if (d.isValid()) planEnds.push(d)
  }
  // 无计划结束日期的任务：按迭代结束日（或今日）估作计划完成。
  const fallbackPlan = end.isValid() ? end.startOf('day') : today

  const points: BurndownPoint[] = []
  for (let i = 0; i < days; i++) {
    const day = start.add(i, 'day')
    const dayEnd = day.endOf('day')
    const done = doneAt.filter((d) => !d.isAfter(dayEnd)).length
    let plannedDone = 0
    for (const d of planEnds) {
      if (!d.isAfter(day)) plannedDone++
    }
    const unscheduled = total - planEnds.length
    if (!fallbackPlan.isAfter(day)) plannedDone += unscheduled
    points.push({
      date: day.format('MM-DD'),
      remaining: total - done,
      ideal: Math.max(0, Math.round(total * (1 - i / duration))),
      planned: Math.max(0, total - plannedDone),
    })
  }
  return points
}

export default function IterationCharts({ tasks, workflows, members, startsOn, endsOn }: ChartsProps) {
  const { t } = useTranslation('iterations')
  const statusData = ['open', 'done', 'cancelled']
    .map((s) => ({
      name: metaLabel(t, taskStatusMeta, s),
      value: tasks.filter((task) => task.status === s).length,
      key: s,
    }))
    .filter((d) => d.value > 0)

  const nameOf = (uid: string) => {
    const m = members.find((x) => x.userId === uid)
    return m ? userLabel(m) : t('common:user.unknown')
  }
  const loadMap = new Map<string, number>()
  for (const task of tasks) {
    if (task.status !== 'open') continue
    const key = task.assigneeId ?? ''
    loadMap.set(key, (loadMap.get(key) ?? 0) + 1)
  }
  const loadData = [...loadMap.entries()]
    .map(([uid, count]) => ({ name: uid ? nameOf(uid) : t('tasks.unassigned'), count }))
    .sort((a, b) => b.count - a.count)

  const burndown = buildBurndown(tasks, workflows, startsOn, endsOn)

  return (
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(320px, 100%), 1fr))', gap: 16 }}>
      <div style={{ background: '#fff', padding: 12, border: '1px solid #f0f0f0', borderRadius: 8 }}>
        <h4 style={{ margin: '4px 0 12px' }}>{t('charts.burndown')}</h4>
        {burndown.length === 0 ? (
          <div style={{ color: '#999', padding: 24 }}>{t('charts.noBurndownData')}</div>
        ) : (
          <ResponsiveContainer width="100%" height={240}>
            <LineChart data={burndown} margin={{ top: 4, right: 12, bottom: 0, left: -16 }}>
              <CartesianGrid strokeDasharray="3 3" />
              <XAxis dataKey="date" fontSize={11} />
              <YAxis allowDecimals={false} fontSize={11} />
              <Tooltip />
              <Legend />
              <Line type="monotone" dataKey="remaining" name={t('charts.actual')} stroke="#1677ff" dot={false} />
              <Line
                type="monotone"
                dataKey="ideal"
                name={t('charts.ideal')}
                stroke="#d46b08"
                strokeDasharray="6 4"
                dot={false}
              />
              <Line
                type="monotone"
                dataKey="planned"
                name={t('charts.planned')}
                stroke="#52c41a"
                strokeDasharray="2 3"
                dot={false}
              />
            </LineChart>
          </ResponsiveContainer>
        )}
      </div>

      <div style={{ background: '#fff', padding: 12, border: '1px solid #f0f0f0', borderRadius: 8 }}>
        <h4 style={{ margin: '4px 0 12px' }}>{t('charts.statusDistribution')}</h4>
        {statusData.length === 0 ? (
          <div style={{ color: '#999', padding: 24 }}>{t('tasks.laneEmpty')}</div>
        ) : (
          <ResponsiveContainer width="100%" height={240}>
            <PieChart>
              <Pie
                data={statusData}
                dataKey="value"
                nameKey="name"
                innerRadius={48}
                outerRadius={80}
                label
              >
                {statusData.map((d) => (
                  <Cell key={d.key} fill={STATUS_COLORS[d.key]} />
                ))}
              </Pie>
              <Tooltip />
              <Legend />
            </PieChart>
          </ResponsiveContainer>
        )}
      </div>

      <div style={{ background: '#fff', padding: 12, border: '1px solid #f0f0f0', borderRadius: 8 }}>
        <h4 style={{ margin: '4px 0 12px' }}>{t('charts.memberLoad')}</h4>
        {loadData.length === 0 ? (
          <div style={{ color: '#999', padding: 24 }}>{t('charts.noOpenTasks')}</div>
        ) : (
          <ResponsiveContainer width="100%" height={240}>
            <BarChart data={loadData} margin={{ top: 4, right: 12, bottom: 0, left: -16 }}>
              <CartesianGrid strokeDasharray="3 3" />
              <XAxis dataKey="name" fontSize={11} />
              <YAxis allowDecimals={false} fontSize={11} />
              <Tooltip />
              <Bar dataKey="count" name={t('charts.openTasks')} fill="#1677ff" radius={[4, 4, 0, 0]} />
            </BarChart>
          </ResponsiveContainer>
        )}
      </div>
    </div>
  )
}
