import { inject, Pipe, PipeTransform } from '@angular/core';
import { UnitFormatterService } from '../services/unit-formatter';

@Pipe({
  name: 'formatDistance',
})
export class FormatDistancePipe implements PipeTransform {
  private readonly unitFormatter = inject(UnitFormatterService);

  public transform(meters: number | null | undefined): string {
    return this.unitFormatter.formatDistance(meters);
  }
}
