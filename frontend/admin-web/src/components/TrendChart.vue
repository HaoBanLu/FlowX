<script setup lang="ts">
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])
const props = defineProps<{ labels: string[]; series: Array<{ name: string; data: number[] }> }>()
const root = ref<HTMLElement>()
let chart: echarts.ECharts | undefined
const resizeObserver = new ResizeObserver(() => {
  if (root.value?.clientWidth) chart?.resize()
})
function render() {
  chart?.setOption({
    color: ['#5d5fef', '#34b27b', '#f59e0b'],
    tooltip: { trigger: 'axis' },
    legend: { bottom: 0 },
    grid: { left: 12, right: 16, top: 24, bottom: 44, containLabel: true },
    xAxis: { type: 'category', boundaryGap: false, data: props.labels },
    yAxis: { type: 'value' },
    series: props.series.map((item) => ({
      ...item,
      type: 'line',
      smooth: true,
      symbol: 'none',
      areaStyle: { opacity: 0.06 }
    }))
  })
}
onMounted(() => {
  if (root.value) {
    chart = echarts.init(root.value)
    render()
    resizeObserver.observe(root.value)
  }
})
watch(() => props.series, render, { deep: true })
onBeforeUnmount(() => {
  resizeObserver.disconnect()
  chart?.dispose()
})
</script>
<template><div ref="root" class="trend-chart" /></template>
<style scoped>
.trend-chart {
  width: 100%;
  height: 320px;
}
</style>
