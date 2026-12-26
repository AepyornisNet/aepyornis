import { inject, Injectable, Pipe, PipeTransform } from '@angular/core';
import { User } from '../services/user';
import { convertElevation, formatElevation } from '../utils/formatters';

@Injectable({
  providedIn: 'root',
})
@Pipe({
  name: 'formatElevation',
})
export class FormatElevationPipe implements PipeTransform {
  private user = inject(User);
  private get elevationUnit(): string {
    return this.user.getUserInfo()()?.profile?.profile.preferred_units.elevation ?? 'm';
  }

  public convert(meters: number): number {
    return convertElevation(meters, this.elevationUnit);
  }

  public transform(meters: number | undefined | null): string {
    return formatElevation(meters, this.elevationUnit);
  }
}
