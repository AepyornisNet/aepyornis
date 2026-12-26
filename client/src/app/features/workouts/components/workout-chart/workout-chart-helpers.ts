import { Plugin } from 'chart.js';
import { MapDataDetails, WorkoutDetail } from '../../../../core/types/workout';

export function isFiniteNumber(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

export function resolveZoneColor(
  mapData: MapDataDetails | undefined,
  metricKey: string,
  index: number | undefined,
  palette: Record<number, string>,
  fallback: string,
): string {
  if (!mapData?.extra_metrics || index === undefined) {
    return fallback;
  }

  const zones = mapData.extra_metrics[metricKey] as (number | null | undefined)[] | undefined;
  if (!zones || index < 0 || index >= zones.length) {
    return fallback;
  }

  const zone = zones[index];
  if (typeof zone !== 'number') {
    return fallback;
  }

  return palette[zone] ?? fallback;
}

export function hasMeaningfulSeries(
  values: (number | null | undefined)[] | undefined,
  allowZero: boolean,
): boolean {
  if (!Array.isArray(values)) {
    return false;
  }

  return values.some(
    (value) =>
      typeof value === 'number' && Number.isFinite(value) && (allowZero || Math.abs(value) > 0),
  );
}

export type PlannedTargetBandPluginContext = {
  showTargets: () => boolean;
  getWorkout: () => WorkoutDetail | null;
  getMapData: () => MapDataDetails | undefined;
  getDatasetMetricKeys: () => string[];
  getViewMode: () => 'time' | 'distance';
};

export function createPlannedTargetBandPlugin(context: PlannedTargetBandPluginContext): Plugin {
  return {
    id: 'plannedTargetBands',
    beforeDatasetsDraw: (chart): void => {
      if (!context.showTargets()) {
        return;
      }

      const steps = context.getWorkout()?.planned_workout?.steps;
      const mapData = context.getMapData();
      const xScale = chart.scales['x'];
      if (!steps?.length || !mapData || !xScale) {
        return;
      }

      const { ctx, chartArea } = chart;
      if (!chartArea) {
        return;
      }

      const datasetMetricKeys = context.getDatasetMetricKeys();
      const viewMode = context.getViewMode();

      ctx.save();
      ctx.beginPath();
      ctx.rect(
        chartArea.left,
        chartArea.top,
        chartArea.right - chartArea.left,
        chartArea.bottom - chartArea.top,
      );
      ctx.clip();

      for (const step of steps) {
        const target = step.target;
        if (
          !target ||
          target.type === 'open' ||
          (!isFiniteNumber(target.resolved_low) && !isFiniteNumber(target.resolved_high))
        ) {
          continue;
        }

        const dsIdx = datasetMetricKeys.indexOf(target.type);
        if (dsIdx < 0) {
          continue;
        }

        const meta = chart.getDatasetMeta(dsIdx);
        const ds = chart.data.datasets[dsIdx];
        const isHidden = meta.hidden === null ? Boolean(ds.hidden) : meta.hidden;
        if (isHidden) {
          continue;
        }

        const yScale = chart.scales[meta.yAxisID || target.type];
        if (!yScale) {
          continue;
        }

        let xStartVal: number | null = null;
        let xEndVal: number | null = null;

        if (viewMode === 'time') {
          if (isFiniteNumber(step.start_index) && mapData.time[step.start_index]) {
            xStartVal = new Date(mapData.time[step.start_index]).valueOf();
          } else if (step.start_time) {
            xStartVal = new Date(step.start_time).valueOf();
          }
          if (isFiniteNumber(step.end_index) && mapData.time[step.end_index]) {
            xEndVal = new Date(mapData.time[step.end_index]).valueOf();
          } else if (step.end_time) {
            xEndVal = new Date(step.end_time).valueOf();
          }
        } else {
          if (
            isFiniteNumber(step.start_index) &&
            isFiniteNumber(mapData.distance[step.start_index])
          ) {
            xStartVal = mapData.distance[step.start_index];
          }
          if (isFiniteNumber(step.end_index) && isFiniteNumber(mapData.distance[step.end_index])) {
            xEndVal = mapData.distance[step.end_index];
          }
        }

        if (xStartVal === null || xEndVal === null || xEndVal <= xStartVal) {
          continue;
        }

        const x1 = xScale.getPixelForValue(xStartVal);
        const x2 = xScale.getPixelForValue(xEndVal);
        if (x2 < chartArea.left || x1 > chartArea.right) {
          continue;
        }

        const yTop = isFiniteNumber(target.resolved_high)
          ? yScale.getPixelForValue(target.resolved_high)
          : chartArea.top;
        const yBottom = isFiniteNumber(target.resolved_low)
          ? yScale.getPixelForValue(target.resolved_low)
          : chartArea.bottom;

        const top = Math.min(yTop, yBottom);
        const height = Math.max(Math.abs(yBottom - yTop), 2);

        ctx.fillStyle = 'rgba(34, 197, 94, 0.16)';
        ctx.fillRect(x1, top, x2 - x1, height);

        ctx.strokeStyle = 'rgba(22, 163, 74, 0.65)';
        ctx.lineWidth = 1;
        ctx.setLineDash([4, 3]);
        if (isFiniteNumber(target.resolved_high)) {
          ctx.beginPath();
          ctx.moveTo(x1, yTop);
          ctx.lineTo(x2, yTop);
          ctx.stroke();
        }
        if (isFiniteNumber(target.resolved_low)) {
          ctx.beginPath();
          ctx.moveTo(x1, yBottom);
          ctx.lineTo(x2, yBottom);
          ctx.stroke();
        }
        ctx.setLineDash([]);
      }

      ctx.restore();
    },
  };
}
