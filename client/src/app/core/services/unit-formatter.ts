import { inject, Service } from '@angular/core';
import {
  convertDistance,
  convertElevation,
  convertSpeed,
  formatDistance,
  formatElevation,
  formatSpeed,
} from '../utils/formatters';
import { User } from './user';

@Service()
export class UnitFormatterService {
  private readonly user = inject(User);

  private get distanceUnit(): string {
    return this.user.getUserInfo()()?.profile?.profile.preferred_units.distance ?? 'km';
  }

  private get elevationUnit(): string {
    return this.user.getUserInfo()()?.profile?.profile.preferred_units.elevation ?? 'm';
  }

  private get speedUnit(): string {
    return this.user.getUserInfo()()?.profile?.profile.preferred_units.speed ?? 'km/h';
  }

  public convertDistance(meters: number | null | undefined): number | null {
    return convertDistance(meters, this.distanceUnit);
  }

  public formatDistance(meters: number | null | undefined): string {
    return formatDistance(meters, this.distanceUnit);
  }

  public convertElevation(meters: number): number {
    return convertElevation(meters, this.elevationUnit);
  }

  public formatElevation(meters: number | undefined | null): string {
    return formatElevation(meters, this.elevationUnit);
  }

  public convertSpeed(metersPerSecond: number, type?: string | null | undefined): number {
    return convertSpeed(metersPerSecond, this.speedUnit, type);
  }

  public formatSpeed(
    metersPerSecond: number | null | undefined,
    type?: string | null | undefined,
  ): string {
    return formatSpeed(metersPerSecond, this.speedUnit, type);
  }
}
