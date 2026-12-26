import { inject, Injectable, Pipe, PipeTransform } from '@angular/core';
import { User } from '../services/user';
import { convertSpeed, formatSpeed } from '../utils/formatters';

@Injectable({
  providedIn: 'root',
})
@Pipe({
  name: 'formatSpeed',
})
export class FormatSpeedPipe implements PipeTransform {
  private user = inject(User);
  private get speedUnit(): string {
    return this.user.getUserInfo()()?.profile?.profile.preferred_units.speed ?? 'km/h';
  }

  public convert(metersPerSecond: number, type?: string | null | undefined): number {
    return convertSpeed(metersPerSecond, this.speedUnit, type);
  }

  public transform(
    metersPerSecond: number | null | undefined,
    type?: string | null | undefined,
  ): string {
    return formatSpeed(metersPerSecond, this.speedUnit, type);
  }
}
