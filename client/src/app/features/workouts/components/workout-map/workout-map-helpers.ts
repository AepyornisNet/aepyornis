import { MapDataDetails } from '../../../../core/types/workout';
import { FTP_ZONE_COLORS, HR_ZONE_COLORS } from '../zone-colors';

export function interpolateTrackColor(value: number): string {
  const normalized = Math.max(0, Math.min(1, value));
  const lowColor = [50, 50, 255];
  const highColor = [50, 255, 50];
  const color = [0, 1, 2].map((i) =>
    Math.floor(normalized * (highColor[i] - lowColor[i]) + lowColor[i]),
  );
  return `rgb(${color.join(',')})`;
}

export function hasNumericData(values: (number | null | undefined)[] | undefined): boolean {
  if (!values || values.length === 0) {
    return false;
  }

  return values.some((value) => typeof value === 'number' && Number.isFinite(value));
}

export function resolveMetricZoneColor(
  mapData: MapDataDetails | null | undefined,
  type: 'heart-rate' | 'power',
  value: number | null | undefined,
  fallback: string,
): string {
  const palette = type === 'heart-rate' ? HR_ZONE_COLORS : FTP_ZONE_COLORS;
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return fallback;
  }

  const zoneRanges = mapData?.zone_ranges?.[type];
  if (!zoneRanges || zoneRanges.length === 0) {
    return fallback;
  }

  for (const zone of zoneRanges) {
    const min = zone.min;
    const max = zone.max;
    const meetsMin = min === null || min === undefined || value >= min;
    const meetsMax = max === null || max === undefined || value <= max;
    if (meetsMin && meetsMax) {
      return palette[zone.zone] ?? fallback;
    }
  }

  return fallback;
}

export function buildMetricLineFeatures(
  positions: [number, number][],
  colorResolver: (index: number) => string,
): GeoJSON.Feature<GeoJSON.LineString, { color: string }>[] {
  const features: GeoJSON.Feature<GeoJSON.LineString, { color: string }>[] = [];

  for (let i = 1; i < positions.length; i++) {
    const prev = positions[i - 1];
    const curr = positions[i];
    features.push({
      type: 'Feature',
      geometry: {
        type: 'LineString',
        coordinates: [
          [prev[1], prev[0]],
          [curr[1], curr[0]],
        ],
      },
      properties: {
        color: colorResolver(i),
      },
    });
  }

  return features;
}
