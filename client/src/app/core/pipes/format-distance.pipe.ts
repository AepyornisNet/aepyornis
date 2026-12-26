import { inject, Injectable, Pipe, PipeTransform } from '@angular/core';
import { User } from '../services/user';
import { convertDistance, formatDistance } from '../utils/formatters';

@Injectable({
  providedIn: 'root',
})
@Pipe({
  name: 'formatDistance',
})
export class FormatDistancePipe implements PipeTransform {
  private user = inject(User);
  private get distanceUnit(): string {
    return this.user.getUserInfo()()?.profile?.profile.preferred_units.distance ?? 'km';
  }

  public convert(meters: number | null | undefined): number | null {
    return convertDistance(meters, this.distanceUnit);
  }

  public transform(meters: number | null | undefined): string {
    return formatDistance(meters, this.distanceUnit);
  }
}
