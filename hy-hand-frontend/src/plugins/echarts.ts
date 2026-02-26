import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { PieChart, GraphChart } from 'echarts/charts'
import { TitleComponent, TooltipComponent, LegendComponent } from 'echarts/components'

const ECHARTS_REGISTER_KEY = '__HY_HAND_ECHARTS_REGISTERED__'
const globalObj = globalThis as Record<string, unknown>

if (!globalObj[ECHARTS_REGISTER_KEY]) {
  use([CanvasRenderer, PieChart, GraphChart, TitleComponent, TooltipComponent, LegendComponent])
  globalObj[ECHARTS_REGISTER_KEY] = true
}

