import { inject, Pipe, PipeTransform } from '@angular/core';
import { UnitFormatterService } from '../services/unit-formatter';

@Pipe({
  name: 'formatSpeed',
})
export class FormatSpeedPipe implements PipeTransform {
  private readonly unitFormatter = inject(UnitFormatterService);

  public transform(
    metersPerSecond: number | null | undefined,
    type?: string | null | undefined,
  ): string {
    return this.unitFormatter.formatSpeed(metersPerSecond, type);
  }
}
