import {
  metersPerMinuteToMinutePerMile,
  metersPerSecondToKilometersPerHour,
  metersPerSecondToMilesPerHour,
  metersToFeet,
  metersToMiles,
} from '../config/units';
import { getWorkoutTypeConfig } from '../types/workout-types';

export function formatDate(value: string | Date | undefined | null): string {
  if (!value) {
    return '';
  }
  const date = value instanceof Date ? value : new Date(value);
  return date.toLocaleDateString();
}

export function formatTime(value: string | Date | undefined | null): string {
  if (!value) {
    return '';
  }
  return new Date(value).toTimeString().substring(0, 8);
}

export function convertDistance(meters: number | null | undefined, unit = 'km'): number | null {
  if (meters === undefined || meters === null || Number.isNaN(meters)) {
    return null;
  }

  if (unit === 'km') {
    return meters / 1000;
  }

  return meters * metersToMiles;
}

export function formatDistance(
  meters: number | null | undefined,
  unit = 'km',
  emptyPlaceholder = '—',
): string {
  const value = convertDistance(meters, unit);
  if (value === null) {
    return emptyPlaceholder;
  }

  const label = unit === 'km' ? 'km' : 'mi';
  return `${value.toFixed(2)} ${label}`;
}

export function convertElevation(meters: number, unit = 'm'): number {
  if (unit === 'm') {
    return meters;
  }
  return meters * metersToFeet;
}

export function formatElevation(
  meters: number | undefined | null,
  unit = 'm',
  emptyPlaceholder = '-',
): string {
  if (meters === undefined || meters === null || Number.isNaN(meters)) {
    return emptyPlaceholder;
  }

  const label = unit === 'm' ? 'm' : 'ft';
  return `${convertElevation(meters, unit).toFixed(0)} ${label}`;
}

export function formatDuration(seconds: number | undefined | null): string {
  const duration = Math.max(0, Math.floor(seconds || 0));
  const hours = Math.floor(duration / 3600);
  const minutes = Math.floor((duration % 3600) / 60);
  const secs = duration % 60;

  if (hours > 0) {
    return `${hours}:${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
  }

  return `${minutes}:${secs.toString().padStart(2, '0')}`;
}

export function formatCompactDuration(
  seconds: number | undefined | null,
  options?: { showSecondsWhenShort?: boolean; emptyPlaceholder?: string },
): string {
  if (seconds === undefined || seconds === null || Number.isNaN(seconds)) {
    return options?.emptyPlaceholder ?? '—';
  }

  const rounded = Math.max(0, Math.round(seconds));
  const hours = Math.floor(rounded / 3600);
  const minutes = Math.floor((rounded % 3600) / 60);
  const secs = rounded % 60;

  if (options?.showSecondsWhenShort) {
    const parts: string[] = [];
    if (hours > 0) {
      parts.push(`${hours}h`);
    }
    if (minutes > 0) {
      parts.push(`${minutes}m`);
    }
    if (hours === 0 && minutes === 0) {
      parts.push(`${secs}s`);
    }
    return parts.join(' ');
  }

  if (hours > 0) {
    return `${hours}h ${minutes}m`;
  }

  return `${minutes}m`;
}

export function convertSpeed(
  metersPerSecond: number,
  speedUnit = 'km/h',
  workoutType?: string | null,
): number {
  if (metersPerSecond === 0) {
    return 0;
  }

  const workoutTypeConfig = getWorkoutTypeConfig(workoutType ?? 'other');

  if (workoutTypeConfig?.pace) {
    const metersPerMinute = metersPerSecond * 60;
    if (speedUnit === 'km/h') {
      return 1000 / metersPerMinute;
    }
    return metersPerMinuteToMinutePerMile / metersPerMinute;
  }

  if (speedUnit === 'km/h') {
    return metersPerSecond * metersPerSecondToKilometersPerHour;
  }

  return metersPerSecond * metersPerSecondToMilesPerHour;
}

export function formatSpeed(
  metersPerSecond: number | null | undefined,
  speedUnit = 'km/h',
  workoutType?: string | null,
  emptyPlaceholder = '-',
): string {
  if (metersPerSecond === undefined || metersPerSecond === null || Number.isNaN(metersPerSecond)) {
    return emptyPlaceholder;
  }

  const workoutTypeConfig = getWorkoutTypeConfig(workoutType ?? 'other');

  if (workoutTypeConfig?.pace) {
    const paceUnit = speedUnit === 'km/h' ? 'km' : 'mi';
    const pace = convertSpeed(metersPerSecond, speedUnit, workoutType);
    let minutes = Math.floor(pace);
    let secs = Math.round((pace - minutes) * 60);
    if (secs === 60) {
      minutes += 1;
      secs = 0;
    }
    return `${minutes}:${secs.toString().padStart(2, '0')} /${paceUnit}`;
  }

  const unitLabel = speedUnit === 'km/h' ? 'km/h' : 'mph';
  return `${convertSpeed(metersPerSecond, speedUnit, workoutType).toFixed(2)} ${unitLabel}`;
}

export function formatWeight(weight: number | undefined | null, emptyPlaceholder = '—'): string {
  if (weight === undefined || weight === null || Number.isNaN(weight)) {
    return emptyPlaceholder;
  }
  return weight.toFixed(1);
}

export function formatSlope(slope: number | undefined | null, emptyPlaceholder = '—'): string {
  if (slope === undefined || slope === null || Number.isNaN(slope)) {
    return emptyPlaceholder;
  }
  return `${(slope * 100).toFixed(1)}%`;
}

const RPM_CADENCE_WORKOUT_TYPES = new Set(['cycling', 'e_biking', 'grinding']);

export function getCadenceUnit(workoutType?: string | null): string {
  if (workoutType && RPM_CADENCE_WORKOUT_TYPES.has(workoutType)) {
    return 'rpm';
  }
  return 'spm';
}

export function formatCadence(
  value: number | null | undefined,
  workoutType?: string | null,
  emptyPlaceholder = '-',
): string {
  if (value === undefined || value === null || Number.isNaN(value)) {
    return emptyPlaceholder;
  }
  return `${Math.round(value)} ${getCadenceUnit(workoutType)}`;
}
