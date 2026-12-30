import { inject, Pipe, PipeTransform } from '@angular/core';
import { UnitFormatterService } from '../services/unit-formatter';

@Pipe({
  name: 'formatElevation',
})
export class FormatElevationPipe implements PipeTransform {
  private readonly unitFormatter = inject(UnitFormatterService);

  public transform(meters: number | undefined | null): string {
    return this.unitFormatter.formatElevation(meters);
  }
}
